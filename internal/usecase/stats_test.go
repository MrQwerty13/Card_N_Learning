package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func newStatsService(t *testing.T) (*StatsService, *studyEnv) {
	t.Helper()
	env := newStudyEnv(t)
	svc := NewStatsService(env.deckSvc.decks, env.cardSvc.cards, env.reviews, env.clock)
	return svc, env
}

func TestStatsEmpty(t *testing.T) {
	svc, env := newStatsService(t)

	st, err := svc.Get(context.Background(), 1)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if st.Decks != 0 || st.Cards.Total != 0 || st.Due != 0 || st.Rating != 0 {
		t.Errorf("empty stats = %+v", st)
	}
	if st.Reviews.Total != 0 || st.Reviews.Accuracy != 0 || st.Reviews.StreakDays != 0 {
		t.Errorf("empty reviews = %+v", st.Reviews)
	}
	if len(st.Reviews.Daily) != 30 {
		t.Errorf("daily points = %d, want 30", len(st.Reviews.Daily))
	}
	for i, d := range st.Reviews.Daily {
		if d.Total != 0 || d.Date == "" {
			t.Errorf("daily[%d] = %+v, want zero row with date", i, d)
		}
	}
	// last point is today (per the service clock)
	want := env.clock.Now().In(time.Local).Format("2006-01-02")
	if got := st.Reviews.Daily[len(st.Reviews.Daily)-1].Date; got != want {
		t.Errorf("last day = %s, want %s", got, want)
	}
}

func TestStatsAggregation(t *testing.T) {
	svc, env := newStatsService(t)
	ctx := context.Background()
	now := env.clock.Now()

	deck := env.deck(t, "D", domain.LangEN)

	// due new card (box 1, overdue)
	dueCard := env.addCard(t, deck.ID, "due", "т", now.Add(-time.Hour))
	// learning card in box 3
	learn := env.addCard(t, deck.ID, "learn", "т", now.AddDate(0, 0, 4))
	if err := env.cardSvc.cards.UpdateSchedule(ctx, 1, learn.ID,
		domain.Schedule{Box: 3, Status: domain.StatusLearning, NextReviewAt: learn.NextReviewAt}, now); err != nil {
		t.Fatal(err)
	}
	// mastered card in box 5
	master := env.addCard(t, deck.ID, "master", "т", now.AddDate(0, 0, 16))
	if err := env.cardSvc.cards.UpdateSchedule(ctx, 1, master.ID,
		domain.Schedule{Box: 5, Status: domain.StatusMastered, NextReviewAt: master.NextReviewAt}, now); err != nil {
		t.Fatal(err)
	}
	// future new card
	env.addCard(t, deck.ID, "future", "т", now.AddDate(0, 0, 1))

	// reviews: today ×2 correct; yesterday ×1 correct + ×1 incorrect;
	// 6 days ago ×1 correct; another user's review must be ignored
	local := func(daysAgo int, hour int) time.Time {
		y, m, d := now.In(time.Local).Date()
		return time.Date(y, m, d-daysAgo, hour, 0, 0, 0, time.Local)
	}
	addReview := func(userID, cardID int64, res domain.ReviewResult, at time.Time) {
		t.Helper()
		if err := env.reviews.Add(ctx, &domain.Review{
			UserID: userID, CardID: cardID, Result: res,
			Mode: domain.ModeCards, Direction: domain.DirectionForward,
			ResponseMS: 100, CreatedAt: at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	addReview(1, dueCard.ID, domain.ResultCorrect, local(0, 10))
	addReview(1, dueCard.ID, domain.ResultCorrect, local(0, 11))
	addReview(1, learn.ID, domain.ResultCorrect, local(1, 10))
	addReview(1, learn.ID, domain.ResultIncorrect, local(1, 11))
	addReview(1, master.ID, domain.ResultCorrect, local(6, 10))
	addReview(2, master.ID, domain.ResultCorrect, local(0, 10)) // foreign user

	st, err := svc.Get(ctx, 1)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if st.Decks != 1 {
		t.Errorf("decks = %d", st.Decks)
	}
	if st.Cards.Total != 4 || st.Cards.New != 2 ||
		st.Cards.Learning != 1 || st.Cards.Mastered != 1 {
		t.Errorf("cards = %+v", st.Cards)
	}
	wantBoxes := [domain.MaxBox]int{2, 0, 1, 0, 1}
	if st.Boxes != wantBoxes {
		t.Errorf("boxes = %v, want %v", st.Boxes, wantBoxes)
	}
	if st.Due != 1 {
		t.Errorf("due = %d, want 1", st.Due)
	}

	// rating: 1 learning + 1 mastered, new cards are free (spec 1.2#3)
	if want := domain.RatingLearning + domain.RatingMastered; st.Rating != want {
		t.Errorf("rating = %d, want %d", st.Rating, want)
	}

	if st.Reviews.Total != 5 || st.Reviews.Correct != 4 {
		t.Errorf("totals = %d/%d, want 5/4", st.Reviews.Total, st.Reviews.Correct)
	}
	if st.Reviews.Accuracy != 80 {
		t.Errorf("accuracy = %v, want 80", st.Reviews.Accuracy)
	}
	// today + yesterday are active, the day before yesterday is not
	if st.Reviews.StreakDays != 2 {
		t.Errorf("streak = %d, want 2", st.Reviews.StreakDays)
	}

	daily := st.Reviews.Daily
	if len(daily) != 30 {
		t.Fatalf("daily = %d", len(daily))
	}
	if got := daily[len(daily)-1]; got.Total != 2 || got.Correct != 2 {
		t.Errorf("today = %+v, want 2/2", got)
	}
	if got := daily[len(daily)-2]; got.Total != 2 || got.Correct != 1 {
		t.Errorf("yesterday = %+v, want 2/1", got)
	}
	if got := daily[len(daily)-3]; got.Total != 0 {
		t.Errorf("day before yesterday = %+v, want 0", got)
	}
	if got := daily[len(daily)-7]; got.Total != 1 || got.Correct != 1 {
		t.Errorf("6 days ago = %+v, want 1/1", got)
	}
}

func TestStatsStreakGraceDay(t *testing.T) {
	svc, env := newStatsService(t)
	ctx := context.Background()
	now := env.clock.Now()
	deck := env.deck(t, "D", domain.LangEN)
	card := env.addCard(t, deck.ID, "w", "т", now)

	// only yesterday: today has no reviews yet → streak stays alive
	y, m, d := now.In(time.Local).Date()
	yesterday := time.Date(y, m, d-1, 12, 0, 0, 0, time.Local)
	if err := env.reviews.Add(ctx, &domain.Review{
		UserID: 1, CardID: card.ID, Result: domain.ResultCorrect,
		Mode: domain.ModeCards, Direction: domain.DirectionForward,
		CreatedAt: yesterday,
	}); err != nil {
		t.Fatal(err)
	}

	st, err := svc.Get(ctx, 1)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if st.Reviews.StreakDays != 1 {
		t.Errorf("streak = %d, want 1 (grace day for today)", st.Reviews.StreakDays)
	}
}
