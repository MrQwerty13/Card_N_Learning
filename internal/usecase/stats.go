package usecase

import (
	"context"
	"math"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// statsDailyDays is the activity window shown in daily statistics.
const statsDailyDays = 30

// StatsService assembles the progress snapshot from decks, cards and
// review history.
type StatsService struct {
	decks   port.DeckRepository
	cards   port.CardRepository
	reviews port.ReviewRepository
	clock   port.Clock
}

// NewStatsService creates a StatsService.
func NewStatsService(decks port.DeckRepository, cards port.CardRepository,
	reviews port.ReviewRepository, clock port.Clock) *StatsService {
	return &StatsService{decks: decks, cards: cards, reviews: reviews, clock: clock}
}

// Get returns aggregated statistics for the user.
func (s *StatsService) Get(ctx context.Context, userID int64) (domain.Stats, error) {
	now := s.clock.Now()

	deckList, err := s.decks.List(ctx, userID, now)
	if err != nil {
		return domain.Stats{}, err
	}
	cards, err := s.cards.ListAll(ctx, userID)
	if err != nil {
		return domain.Stats{}, err
	}
	total, correct, err := s.reviews.Totals(ctx, userID)
	if err != nil {
		return domain.Stats{}, err
	}

	var st domain.Stats
	st.Decks = len(deckList)
	st.Cards.Total = len(cards)
	st.Rating = domain.RatingOf(cards)
	for _, c := range cards {
		switch c.Status {
		case domain.StatusNew:
			st.Cards.New++
		case domain.StatusLearning:
			st.Cards.Learning++
		case domain.StatusMastered:
			st.Cards.Mastered++
		}
		if c.Box >= 1 && c.Box <= domain.MaxBox {
			st.Boxes[c.Box-1]++
		}
		if !c.NextReviewAt.After(now) {
			st.Due++
		}
	}

	st.Reviews.Total = total
	st.Reviews.Correct = correct
	if total > 0 {
		// One decimal place, e.g. 76.4.
		st.Reviews.Accuracy = math.Round(float64(correct)*1000/float64(total)) / 10
	}

	since := startOfLocalDay(now, statsDailyDays-1)
	rows, err := s.reviews.Since(ctx, userID, since)
	if err != nil {
		return domain.Stats{}, err
	}
	st.Reviews.Daily = buildDaily(now, rows)
	st.Reviews.StreakDays = streakOf(st.Reviews.Daily)
	return st, nil
}

// startOfLocalDay returns midnight (local) of the day n days before now.
// The app runs on the user's machine, so local days match their calendar.
func startOfLocalDay(now time.Time, daysAgo int) time.Time {
	y, m, d := now.In(time.Local).Date()
	return time.Date(y, m, d-daysAgo, 0, 0, 0, 0, time.Local)
}

// buildDaily fills the last statsDailyDays local days (ascending) with
// zero rows for days without activity.
func buildDaily(now time.Time, rows []domain.Review) []domain.DailyPoint {
	type counts struct{ total, correct int }
	byDay := map[string]counts{}
	for _, r := range rows {
		day := r.CreatedAt.In(time.Local).Format("2006-01-02")
		c := byDay[day]
		c.total++
		if r.Result == domain.ResultCorrect {
			c.correct++
		}
		byDay[day] = c
	}

	local := now.In(time.Local)
	daily := make([]domain.DailyPoint, 0, statsDailyDays)
	for i := statsDailyDays - 1; i >= 0; i-- {
		day := local.AddDate(0, 0, -i)
		key := day.Format("2006-01-02")
		c := byDay[key]
		daily = append(daily, domain.DailyPoint{
			Date: key, Total: c.total, Correct: c.correct,
		})
	}
	return daily
}

// streakOf counts consecutive active days ending today; if today has no
// activity yet, yesterday still keeps the streak alive.
func streakOf(daily []domain.DailyPoint) int {
	streak := 0
	for i := len(daily) - 1; i >= 0; i-- {
		if daily[i].Total == 0 {
			if i == len(daily)-1 {
				continue // today is not over yet — grace day
			}
			break
		}
		streak++
	}
	return streak
}
