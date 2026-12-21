package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

type studyEnv struct {
	svc     *StudyService
	deckSvc *DeckService
	cardSvc *CardService
	reviews *fakeReviews
	clock   *fakeClock
}

func newStudyEnv(t *testing.T) *studyEnv {
	t.Helper()
	decks := newFakeDecks()
	cards := newFakeCards()
	reviews := newFakeReviews()
	clock := &fakeClock{t: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	// Mirror the SQLite ON DELETE CASCADE chain: deck → cards → reviews.
	decks.onDelete = func(userID, deckID int64) {
		_ = cards.DeleteByDeck(context.Background(), userID, deckID)
	}
	cards.onCardDeleted = func(cardID int64) {
		reviews.removeForCard(cardID)
	}
	return &studyEnv{
		svc:     NewStudyService(decks, cards, reviews, clock),
		deckSvc: NewDeckService(decks, cards, clock),
		cardSvc: NewCardService(decks, cards, clock),
		reviews: reviews,
		clock:   clock,
	}
}

func (e *studyEnv) addCard(t *testing.T, deckID int64, word, trans string, next time.Time) domain.Card {
	t.Helper()
	card, err := e.cardSvc.Add(context.Background(), 1, deckID, word, trans, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// Add pins next_review_at to "now"; move it for queue tests.
	card.NextReviewAt = next
	if err := e.cardSvc.cards.UpdateSchedule(context.Background(), 1, card.ID,
		domain.Schedule{Box: card.Box, Status: card.Status, NextReviewAt: next}, next); err != nil {
		t.Fatal(err)
	}
	return card
}

func (e *studyEnv) deck(t *testing.T, title string, lang domain.Language) domain.Deck {
	t.Helper()
	d, err := e.deckSvc.Create(context.Background(), 1, title, lang)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestQueueDueOrderLimitAndShuffle(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deck := env.deck(t, "D", domain.LangEN)
	now := env.clock.Now()

	// three due (increasing overdue), one future
	env.addCard(t, deck.ID, "w1", "т1", now.Add(-48*time.Hour))
	env.addCard(t, deck.ID, "w2", "т2", now.Add(-24*time.Hour))
	env.addCard(t, deck.ID, "w3", "т3", now.Add(-time.Hour))
	env.addCard(t, deck.ID, "w4", "т4", now.Add(48*time.Hour))

	items, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeDue, Shuffle: false})
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("due = %d, want 3", len(items))
	}
	// most overdue first (F7)
	if items[0].Card.Word != "w1" || items[1].Card.Word != "w2" || items[2].Card.Word != "w3" {
		t.Errorf("order = %s, %s, %s", items[0].Card.Word, items[1].Card.Word, items[2].Card.Word)
	}

	// limit keeps the most overdue cards
	limited, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeDue, Limit: 2, Shuffle: false})
	if err != nil || len(limited) != 2 || limited[0].Card.Word != "w1" {
		t.Errorf("limited = %+v, %v", limited, err)
	}

	// shuffle changes the order but not the set
	shuffled, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeDue, Shuffle: true})
	if err != nil || len(shuffled) != 3 {
		t.Fatalf("shuffled = %d, %v", len(shuffled), err)
	}
	seen := map[string]bool{}
	for _, it := range shuffled {
		seen[it.Card.Word] = true
	}
	if len(seen) != 3 {
		t.Errorf("shuffle changed the set: %v", seen)
	}
}

func TestQueueScopes(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deckA := env.deck(t, "A", domain.LangEN)
	deckB := env.deck(t, "B", domain.LangFR)
	now := env.clock.Now()

	env.addCard(t, deckA.ID, "a1", "т", now)
	env.addCard(t, deckA.ID, "a2", "т", now)
	env.addCard(t, deckB.ID, "b1", "т", now)

	// scope=all
	items, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeAll, Shuffle: false})
	if err != nil || len(items) != 3 {
		t.Fatalf("all = %d, %v", len(items), err)
	}

	// scope=deck
	items, err = env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeDeck, DeckID: deckB.ID, Shuffle: false})
	if err != nil || len(items) != 1 || items[0].Card.Word != "b1" {
		t.Fatalf("deck = %+v, %v", items, err)
	}

	// validation: scope=deck without id, bad scope, missing deck
	if _, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeDeck}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("no deck id err = %v", err)
	}
	if _, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: "everything"}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("bad scope err = %v", err)
	}
	if _, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeDeck, DeckID: 999}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing deck err = %v", err)
	}
	if _, err := env.svc.Queue(ctx, 1, QueueOptions{Scope: ScopeAll, Limit: -1}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("negative limit err = %v", err)
	}
}

func TestQueueChoiceOptions(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deck := env.deck(t, "D", domain.LangEN)
	now := env.clock.Now()

	words := [][2]string{
		{"cat", "кот"}, {"dog", "собака"}, {"bird", "птица"}, {"fish", "рыба"}, {"tree", "дерево"},
	}
	for _, w := range words {
		env.addCard(t, deck.ID, w[0], w[1], now)
	}

	items, err := env.svc.Queue(ctx, 1, QueueOptions{
		Scope: ScopeDeck, DeckID: deck.ID, Shuffle: false,
		Mode: domain.ModeChoice, Direction: domain.DirectionForward,
	})
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if len(items) != 5 {
		t.Fatalf("items = %d", len(items))
	}
	for _, item := range items {
		if len(item.Options) != 4 {
			t.Fatalf("options for %q = %d", item.Card.Word, len(item.Options))
		}
		// correct translation must be among the options
		found := false
		seen := map[string]bool{}
		for _, o := range item.Options {
			if o == item.Card.Translation {
				found = true
			}
			if seen[o] {
				t.Errorf("duplicate option %q for %q", o, item.Card.Word)
			}
			seen[o] = true
		}
		if !found {
			t.Errorf("correct answer missing for %q: %v", item.Card.Word, item.Options)
		}
	}

	// reverse direction: options are foreign words, correct is the word
	items, err = env.svc.Queue(ctx, 1, QueueOptions{
		Scope: ScopeDeck, DeckID: deck.ID, Shuffle: false,
		Mode: domain.ModeChoice, Direction: domain.DirectionReverse,
	})
	if err != nil {
		t.Fatalf("reverse Queue: %v", err)
	}
	for _, item := range items {
		found := false
		for _, o := range item.Options {
			if o == item.Card.Word {
				found = true
			}
		}
		if !found {
			t.Errorf("correct word missing for %q: %v", item.Card.Word, item.Options)
		}
	}
}

func TestQueueChoiceNeedsFourCards(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deck := env.deck(t, "D", domain.LangEN)
	now := env.clock.Now()
	for _, w := range [][2]string{{"a", "а"}, {"b", "б"}, {"c", "в"}} {
		env.addCard(t, deck.ID, w[0], w[1], now)
	}

	_, err := env.svc.Queue(ctx, 1, QueueOptions{
		Scope: ScopeDeck, DeckID: deck.ID, Mode: domain.ModeChoice, Direction: domain.DirectionForward,
	})
	if !errors.Is(err, domain.ErrValidation) || !strings.Contains(err.Error(), "at least 4") {
		t.Errorf("err = %v", err)
	}
}

func TestQueueChoicePullsFromWholeVocabulary(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deckA := env.deck(t, "A", domain.LangEN)
	deckB := env.deck(t, "B", domain.LangEN)
	now := env.clock.Now()

	// deckA has 4 cards but two share the same translation, so the deck
	// pool alone cannot provide 4 distinct options — the rest is taken
	// from the whole vocabulary (deckB).
	env.addCard(t, deckA.ID, "a1", "т1", now)
	env.addCard(t, deckA.ID, "a2", "т1", now) // duplicate translation
	env.addCard(t, deckA.ID, "a3", "т3", now)
	env.addCard(t, deckA.ID, "a4", "т4", now)
	env.addCard(t, deckB.ID, "b1", "т5", now)
	env.addCard(t, deckB.ID, "b2", "т6", now)

	items, err := env.svc.Queue(ctx, 1, QueueOptions{
		Scope: ScopeDeck, DeckID: deckA.ID, Shuffle: false,
		Mode: domain.ModeChoice, Direction: domain.DirectionForward,
	})
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if len(items) != 4 {
		t.Fatalf("items = %d", len(items))
	}
	for _, item := range items {
		if len(item.Options) != 4 {
			t.Errorf("options for %q = %v", item.Card.Word, item.Options)
		}
	}
}

func TestSubmitAnswers(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deck := env.deck(t, "D", domain.LangEN)
	now := env.clock.Now()

	card := env.addCard(t, deck.ID, "cat", "кот", now)

	// correct answer: box 1 → 2, learning, +2 days
	applied, err := env.svc.SubmitAnswers(ctx, 1, []Answer{{
		CardID: card.ID, Result: domain.ResultCorrect,
		Mode: domain.ModeCards, Direction: domain.DirectionForward, ResponseMS: 1500,
	}})
	if err != nil {
		t.Fatalf("SubmitAnswers: %v", err)
	}
	if len(applied) != 1 || applied[0].Box != 2 || applied[0].Status != domain.StatusLearning {
		t.Fatalf("applied = %+v", applied)
	}
	if want := now.AddDate(0, 0, 2); !applied[0].NextReviewAt.Equal(want) {
		t.Errorf("next = %v, want %v", applied[0].NextReviewAt, want)
	}

	// review history recorded with mode/direction/response time
	all := env.reviews.all()
	if len(all) != 1 {
		t.Fatalf("reviews = %d", len(all))
	}
	rv := all[0]
	if rv.CardID != card.ID || rv.Result != domain.ResultCorrect ||
		rv.Mode != domain.ModeCards || rv.Direction != domain.DirectionForward ||
		rv.ResponseMS != 1500 {
		t.Errorf("review = %+v", rv)
	}

	// the card itself was updated in storage
	got, err := env.cardSvc.cards.Get(ctx, 1, card.ID)
	if err != nil || got.Box != 2 || got.Status != domain.StatusLearning {
		t.Errorf("stored card = %+v, %v", got, err)
	}
}

func TestSubmitAnswersIncorrectAndBatch(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deck := env.deck(t, "D", domain.LangEN)
	now := env.clock.Now()

	c1 := env.addCard(t, deck.ID, "w1", "т1", now)
	c2 := env.addCard(t, deck.ID, "w2", "т2", now)
	// put c1 into box 3 first
	if err := env.cardSvc.cards.UpdateSchedule(ctx, 1, c1.ID,
		domain.Schedule{Box: 3, Status: domain.StatusLearning, NextReviewAt: now}, now); err != nil {
		t.Fatal(err)
	}

	applied, err := env.svc.SubmitAnswers(ctx, 1, []Answer{
		{CardID: c1.ID, Result: domain.ResultIncorrect, Mode: domain.ModeTyping, Direction: domain.DirectionReverse},
		{CardID: c2.ID, Result: domain.ResultCorrect, Mode: domain.ModeChoice, Direction: domain.DirectionForward},
	})
	if err != nil {
		t.Fatalf("SubmitAnswers: %v", err)
	}
	if len(applied) != 2 {
		t.Fatalf("applied = %d", len(applied))
	}
	// incorrect: box 3 → 1, +1 day, learning
	if applied[0].Box != 1 || applied[0].Status != domain.StatusLearning {
		t.Errorf("incorrect applied = %+v", applied[0])
	}
	if want := now.AddDate(0, 0, 1); !applied[0].NextReviewAt.Equal(want) {
		t.Errorf("incorrect next = %v, want %v", applied[0].NextReviewAt, want)
	}
	// correct: box 1 → 2
	if applied[1].Box != 2 {
		t.Errorf("correct applied = %+v", applied[1])
	}
	if n := len(env.reviews.all()); n != 2 {
		t.Errorf("reviews = %d", n)
	}
}

func TestSubmitAnswersValidation(t *testing.T) {
	ctx := context.Background()
	env := newStudyEnv(t)
	deck := env.deck(t, "D", domain.LangEN)
	card := env.addCard(t, deck.ID, "w", "т", env.clock.Now())

	base := Answer{CardID: card.ID, Result: domain.ResultCorrect, Mode: domain.ModeCards, Direction: domain.DirectionForward}

	if _, err := env.svc.SubmitAnswers(ctx, 1, nil); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty err = %v", err)
	}
	badResult := base
	badResult.Result = "maybe"
	if _, err := env.svc.SubmitAnswers(ctx, 1, []Answer{badResult}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("bad result err = %v", err)
	}
	badMode := base
	badMode.Mode = "quiz"
	if _, err := env.svc.SubmitAnswers(ctx, 1, []Answer{badMode}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("bad mode err = %v", err)
	}
	negMS := base
	negMS.ResponseMS = -1
	if _, err := env.svc.SubmitAnswers(ctx, 1, []Answer{negMS}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("negative ms err = %v", err)
	}
	if _, err := env.svc.SubmitAnswers(ctx, 1, []Answer{base, base}); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("duplicate card err = %v", err)
	}
	foreign := base
	foreign.CardID = 999
	if _, err := env.svc.SubmitAnswers(ctx, 1, []Answer{foreign}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing card err = %v", err)
	}
	// nothing was stored for invalid input
	if n := len(env.reviews.all()); n != 0 {
		t.Errorf("reviews stored despite errors = %d", n)
	}
}
