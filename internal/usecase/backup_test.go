package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func newBackupService(t *testing.T, env *studyEnv) *BackupService {
	t.Helper()
	return NewBackupService(env.deckSvc.decks, env.cardSvc.cards, env.reviews, env.clock)
}

// seedSource fills an env with a deck, two cards (different schedules)
// and two reviews; returns the deck id.
func seedSource(t *testing.T, env *studyEnv) int64 {
	t.Helper()
	ctx := context.Background()
	now := env.clock.Now()
	deck := env.deck(t, "Travel", domain.LangEN)

	cat := env.addCard(t, deck.ID, "cat", "кот", now.AddDate(0, 0, 4))
	if err := env.cardSvc.cards.UpdateSchedule(ctx, 1, cat.ID,
		domain.Schedule{Box: 3, Status: domain.StatusLearning, NextReviewAt: cat.NextReviewAt}, now); err != nil {
		t.Fatal(err)
	}
	env.addCard(t, deck.ID, "dog", "собака", now.AddDate(0, 0, 1))

	for _, r := range []struct {
		res domain.ReviewResult
		at  time.Time
	}{
		{domain.ResultCorrect, now.AddDate(0, 0, -1)},
		{domain.ResultIncorrect, now},
	} {
		if err := env.reviews.Add(ctx, &domain.Review{
			UserID: 1, CardID: cat.ID, Result: r.res,
			Mode: domain.ModeCards, Direction: domain.DirectionForward,
			ResponseMS: 500, CreatedAt: r.at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return deck.ID
}

func TestBackupExportRoundTrip(t *testing.T) {
	ctx := context.Background()
	src := newStudyEnv(t)
	seedSource(t, src)

	backup, err := newBackupService(t, src).Export(ctx, 1)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if backup.Format != domain.BackupFormat || backup.Version != domain.BackupVersion {
		t.Fatalf("header = %s/%d", backup.Format, backup.Version)
	}
	if len(backup.Decks) != 1 || len(backup.Decks[0].Cards) != 2 {
		t.Fatalf("decks/cards = %d/%d", len(backup.Decks), len(backup.Decks[0].Cards))
	}
	if len(backup.Reviews) != 2 {
		t.Fatalf("reviews = %d", len(backup.Reviews))
	}
	if err := backup.Validate(); err != nil {
		t.Fatalf("exported file must validate: %v", err)
	}
	// schedule is preserved in the file
	var catFile domain.BackupCard
	for _, c := range backup.Decks[0].Cards {
		if c.Word == "cat" {
			catFile = c
		}
	}
	if catFile.Box != 3 || catFile.Status != domain.StatusLearning {
		t.Errorf("cat schedule in file = box %d %s", catFile.Box, catFile.Status)
	}

	// import into a fresh environment
	dst := newStudyEnv(t)
	res, err := newBackupService(t, dst).Import(ctx, 1, backup, ImportMerge)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if res.DecksCreated != 1 || res.CardsCreated != 2 || res.ReviewsImported != 2 {
		t.Fatalf("result = %+v", res)
	}

	// cards keep their Leitner schedule
	cards, err := dst.cardSvc.cards.ListAll(ctx, 1)
	if err != nil || len(cards) != 2 {
		t.Fatalf("cards = %d, %v", len(cards), err)
	}
	var catID int64
	for _, c := range cards {
		if c.Word == "cat" {
			catID = c.ID
			if c.Box != 3 || c.Status != domain.StatusLearning {
				t.Errorf("cat after import = box %d %s", c.Box, c.Status)
			}
			if !c.NextReviewAt.Equal(src.clock.Now().AddDate(0, 0, 4)) {
				t.Errorf("cat next = %v", c.NextReviewAt)
			}
		}
	}

	// reviews are attached to the right (new) card ids
	var wrong int
	for _, r := range dst.reviews.all() {
		if r.CardID != catID {
			wrong++
		}
	}
	if wrong != 0 {
		t.Errorf("%d reviews attached to the wrong card", wrong)
	}

	// stats survive the round trip
	st, err := NewStatsService(dst.deckSvc.decks, dst.cardSvc.cards, dst.reviews, dst.clock).Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if st.Decks != 1 || st.Cards.Total != 2 || st.Reviews.Total != 2 || st.Reviews.Correct != 1 {
		t.Errorf("stats after import = %+v", st)
	}
}

func TestBackupImportMergeSkipsDuplicates(t *testing.T) {
	ctx := context.Background()
	src := newStudyEnv(t)
	seedSource(t, src)
	backup, err := newBackupService(t, src).Export(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	// destination already has the same deck with one of the cards
	dst := newStudyEnv(t)
	deck := dst.deck(t, "Travel", domain.LangEN)
	existing := dst.addCard(t, deck.ID, "cat", "по-старому", dst.clock.Now())
	// give it a distinctive schedule that must NOT be overwritten
	if err := dst.cardSvc.cards.UpdateSchedule(ctx, 1, existing.ID,
		domain.Schedule{Box: 5, Status: domain.StatusMastered, NextReviewAt: existing.NextReviewAt}, dst.clock.Now()); err != nil {
		t.Fatal(err)
	}

	res, err := newBackupService(t, dst).Import(ctx, 1, backup, ImportMerge)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if res.DecksMerged != 1 || res.DecksCreated != 0 {
		t.Errorf("decks = created %d, merged %d", res.DecksCreated, res.DecksMerged)
	}
	if res.CardsCreated != 1 || res.CardsSkipped != 1 {
		t.Errorf("cards = created %d, skipped %d", res.CardsCreated, res.CardsSkipped)
	}
	// both source reviews belong to the skipped card — they must not be
	// duplicated on the destination side
	if res.ReviewsImported != 0 {
		t.Errorf("reviews imported = %d, want 0 (skipped card keeps its history)", res.ReviewsImported)
	}
	if got := len(dst.reviews.all()); got != 0 {
		t.Errorf("destination reviews = %d, want 0", got)
	}

	// existing card keeps its translation and schedule
	cat, err := dst.cardSvc.cards.Get(ctx, 1, existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cat.Translation != "по-старому" || cat.Box != 5 || cat.Status != domain.StatusMastered {
		t.Errorf("existing card was modified: %+v", cat)
	}
	// exactly two cards in total (no duplicates)
	all, _ := dst.cardSvc.cards.ListAll(ctx, 1)
	if len(all) != 2 {
		t.Errorf("total cards = %d, want 2", len(all))
	}
}

func TestBackupImportReplace(t *testing.T) {
	ctx := context.Background()
	src := newStudyEnv(t)
	seedSource(t, src)
	backup, err := newBackupService(t, src).Export(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	// destination has different data that must disappear completely
	dst := newStudyEnv(t)
	oldDeck := dst.deck(t, "Old", domain.LangFR)
	oldCard := dst.addCard(t, oldDeck.ID, "chat", "кот (fr)", dst.clock.Now())
	if err := dst.reviews.Add(ctx, &domain.Review{
		UserID: 1, CardID: oldCard.ID, Result: domain.ResultCorrect,
		Mode: domain.ModeCards, Direction: domain.DirectionForward,
		CreatedAt: dst.clock.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	res, err := newBackupService(t, dst).Import(ctx, 1, backup, ImportReplace)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if res.DecksCreated != 1 || res.CardsCreated != 2 || res.ReviewsImported != 2 {
		t.Fatalf("result = %+v", res)
	}

	decks, err := dst.deckSvc.List(ctx, 1)
	if err != nil || len(decks) != 1 || decks[0].Title != "Travel" {
		t.Fatalf("decks after replace = %+v, %v", decks, err)
	}
	all, _ := dst.cardSvc.cards.ListAll(ctx, 1)
	if len(all) != 2 {
		t.Errorf("cards after replace = %d, want 2", len(all))
	}
	// old history is gone (cascade), only the file's two reviews remain
	if got := len(dst.reviews.all()); got != 2 {
		t.Errorf("reviews after replace = %d, want 2", got)
	}
	// old deck id no longer resolves
	if _, err := dst.deckSvc.decks.Get(ctx, 1, oldDeck.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("old deck err = %v, want not found", err)
	}
}

func TestBackupValidation(t *testing.T) {
	valid := func() domain.Backup {
		return domain.Backup{
			Format: domain.BackupFormat, Version: domain.BackupVersion,
			Decks: []domain.BackupDeck{{
				Title: "D", Language: domain.LangEN,
				Cards: []domain.BackupCard{{
					Ref: 1, Word: "cat", Translation: "кот",
					Status: domain.StatusNew, Box: 1,
				}},
			}},
			Reviews: []domain.BackupReview{{
				CardRef: 1, Result: domain.ResultCorrect,
				Mode: domain.ModeCards, Direction: domain.DirectionForward,
			}},
		}
	}

	cases := map[string]func(*domain.Backup){
		"bad format":  func(b *domain.Backup) { b.Format = "other" },
		"bad version": func(b *domain.Backup) { b.Version = 99 },
		"empty word":  func(b *domain.Backup) { b.Decks[0].Cards[0].Word = " " },
		"bad box":     func(b *domain.Backup) { b.Decks[0].Cards[0].Box = 0 },
		"bad status":  func(b *domain.Backup) { b.Decks[0].Cards[0].Status = "meh" },
		"zero ref":    func(b *domain.Backup) { b.Decks[0].Cards[0].Ref = 0 },
		"dup ref": func(b *domain.Backup) {
			b.Decks[0].Cards = append(b.Decks[0].Cards, domain.BackupCard{
				Ref: 1, Word: "dog", Translation: "собака",
				Status: domain.StatusNew, Box: 1,
			})
		},
		"unknown ref":  func(b *domain.Backup) { b.Reviews[0].CardRef = 7 },
		"bad review":   func(b *domain.Backup) { b.Reviews[0].Result = "maybe" },
		"dup deck":     func(b *domain.Backup) { b.Decks = append(b.Decks, b.Decks[0]) },
		"bad language": func(b *domain.Backup) { b.Decks[0].Language = "xx" },
	}
	for name, mutate := range cases {
		b := valid()
		mutate(&b)
		if err := b.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s: err = %v, want validation error", name, err)
		}
	}

	// duplicate word inside a deck
	b := valid()
	b.Decks[0].Cards = append(b.Decks[0].Cards, domain.BackupCard{
		Ref: 2, Word: " CAT ", Translation: "другой",
		Status: domain.StatusNew, Box: 1,
	})
	if err := b.Validate(); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("dup word: err = %v", err)
	}

	// valid file passes
	if ok := valid(); ok.Validate() != nil {
		t.Errorf("valid file rejected: %v", ok.Validate())
	}
}

func TestBackupImportBadMode(t *testing.T) {
	env := newStudyEnv(t)
	b := domain.Backup{Format: domain.BackupFormat, Version: domain.BackupVersion}
	_, err := newBackupService(t, env).Import(context.Background(), 1, b, "wipe")
	if !errors.Is(err, domain.ErrValidation) {
		t.Errorf("err = %v, want validation", err)
	}
}
