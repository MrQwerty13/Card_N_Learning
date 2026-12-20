package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// newCardService returns card and deck services sharing the same in-memory
// repositories, plus the fake clock.
func newCardService(t *testing.T) (*CardService, *DeckService, *fakeClock) {
	t.Helper()
	decks := newFakeDecks()
	cards := newFakeCards()
	clock := &fakeClock{t: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	return NewCardService(decks, cards, clock), NewDeckService(decks, cards, clock), clock
}

func mustDeck(t *testing.T, svc *DeckService, ctx context.Context, title string, lang domain.Language) domain.Deck {
	t.Helper()
	d, err := svc.Create(ctx, 1, title, lang)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestAddCard(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, clock := newCardService(t)
	deck := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)

	card, err := svc.Add(ctx, 1, deck.ID, "  Hello ", "привет", "Hello there!", "")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if card.Word != "Hello" || card.Translation != "привет" {
		t.Errorf("card = %+v", card)
	}
	if card.Status != domain.StatusNew || card.Box != 1 {
		t.Errorf("initial schedule = %s/%d", card.Status, card.Box)
	}
	if !card.NextReviewAt.Equal(clock.Now()) {
		t.Errorf("NextReviewAt = %v, want now", card.NextReviewAt)
	}
}

func TestAddCardRejectsDuplicates(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deck := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)

	if _, err := svc.Add(ctx, 1, deck.ID, "Haus", "дом", "", ""); err != nil {
		t.Fatal(err)
	}
	// same word with different case/whitespace → duplicate
	_, err := svc.Add(ctx, 1, deck.ID, "  haus ", "коттедж", "", "")
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("dup err = %v, want ErrDuplicate", err)
	}
	// the same word in another deck is allowed
	other := mustDeck(t, deckSvc, ctx, "B", domain.LangEN)
	if _, err := svc.Add(ctx, 1, other.ID, "HAUS", "дом", "", ""); err != nil {
		t.Errorf("same word in other deck: %v", err)
	}
}

func TestAddCardValidationAndOwnership(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deck := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)

	if _, err := svc.Add(ctx, 1, deck.ID, " ", "т", "", ""); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty word err = %v", err)
	}
	if _, err := svc.Add(ctx, 1, deck.ID, "x", " ", "", ""); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty translation err = %v", err)
	}
	if _, err := svc.Add(ctx, 1, 999, "x", "y", "", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing deck err = %v", err)
	}
	if _, err := svc.Add(ctx, 2, deck.ID, "x", "y", "", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign deck err = %v", err)
	}
}

func TestListCardsWithSearch(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deck := mustDeck(t, deckSvc, ctx, "A", domain.LangFR)

	for _, c := range [][2]string{{"chat", "кот"}, {"chien", "собака"}, {"oiseau", "птица"}} {
		if _, err := svc.Add(ctx, 1, deck.ID, c[0], c[1], "", ""); err != nil {
			t.Fatal(err)
		}
	}
	all, err := svc.List(ctx, 1, deck.ID, "")
	if err != nil || len(all) != 3 {
		t.Fatalf("all = %d, %v", len(all), err)
	}
	found, err := svc.List(ctx, 1, deck.ID, "CHA")
	if err != nil || len(found) != 1 || found[0].Word != "chat" {
		t.Errorf("search word = %+v, %v", found, err)
	}
	found, err = svc.List(ctx, 1, deck.ID, "птиц")
	if err != nil || len(found) != 1 || found[0].Word != "oiseau" {
		t.Errorf("search translation = %+v, %v", found, err)
	}
	if _, err := svc.List(ctx, 1, 999, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing deck err = %v", err)
	}
}

func TestUpdateCardEditAndMove(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deckA := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)
	deckB := mustDeck(t, deckSvc, ctx, "B", domain.LangEN)

	card, err := svc.Add(ctx, 1, deckA.ID, "cat", "кот", "", "")
	if err != nil {
		t.Fatal(err)
	}

	newTrans := "котик"
	updated, err := svc.Update(ctx, 1, card.ID, domain.CardUpdate{Translation: &newTrans})
	if err != nil || updated.Translation != "котик" {
		t.Fatalf("Update = %+v, %v", updated, err)
	}

	// move to another deck of the same language
	updated, err = svc.Update(ctx, 1, card.ID, domain.CardUpdate{DeckID: &deckB.ID})
	if err != nil || updated.DeckID != deckB.ID {
		t.Fatalf("move = %+v, %v", updated, err)
	}
}

func TestUpdateCardRejectsCrossLanguageMove(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deckEN := mustDeck(t, deckSvc, ctx, "EN", domain.LangEN)
	deckFR := mustDeck(t, deckSvc, ctx, "FR", domain.LangFR)

	card, err := svc.Add(ctx, 1, deckEN.ID, "cat", "кот", "", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(ctx, 1, card.ID, domain.CardUpdate{DeckID: &deckFR.ID})
	if !errors.Is(err, domain.ErrValidation) {
		t.Errorf("cross-language move err = %v", err)
	}
}

func TestUpdateCardRejectsDuplicateInTargetDeck(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deckA := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)
	deckB := mustDeck(t, deckSvc, ctx, "B", domain.LangEN)

	if _, err := svc.Add(ctx, 1, deckA.ID, "cat", "кот", "", ""); err != nil {
		t.Fatal(err)
	}
	// "cat" in deck B is a different deck — allowed; "dog" will clash with it
	if _, err := svc.Add(ctx, 1, deckB.ID, "cat", "кот", "", ""); err != nil {
		t.Fatal(err)
	}
	mover, err := svc.Add(ctx, 1, deckB.ID, "dog", "собака", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// rename into an existing word of the same deck
	cat := "CAT"
	if _, err := svc.Update(ctx, 1, mover.ID, domain.CardUpdate{Word: &cat}); !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("rename to existing err = %v", err)
	}
	// move a card onto a deck that already has the same word:
	// deckB's "cat" → deckA, where "cat" already exists
	catB, err := svc.List(ctx, 1, deckB.ID, "cat")
	if err != nil || len(catB) != 1 {
		t.Fatalf("find cat in B: %v", err)
	}
	if _, err := svc.Update(ctx, 1, catB[0].ID, domain.CardUpdate{DeckID: &deckA.ID}); !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("move onto duplicate err = %v", err)
	}
}

func TestUpdateCardNoopKeepsWorking(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deck := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)

	card, err := svc.Add(ctx, 1, deck.ID, "same", "тот же", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// sending the same word back must not be treated as a duplicate
	same := "  SAME "
	updated, err := svc.Update(ctx, 1, card.ID, domain.CardUpdate{Word: &same})
	if err != nil {
		t.Fatalf("noop word update: %v", err)
	}
	if updated.ID != card.ID {
		t.Errorf("wrong card: %+v", updated)
	}
	// untouched update (only note) also works
	note := "записка"
	if _, err := svc.Update(ctx, 1, card.ID, domain.CardUpdate{Note: &note}); err != nil {
		t.Errorf("note update: %v", err)
	}
}

func TestUpdateAndDeleteCardOwnership(t *testing.T) {
	ctx := context.Background()
	svc, deckSvc, _ := newCardService(t)
	deck := mustDeck(t, deckSvc, ctx, "A", domain.LangEN)

	card, err := svc.Add(ctx, 1, deck.ID, "w", "т", "", "")
	if err != nil {
		t.Fatal(err)
	}
	note := "x"
	if _, err := svc.Update(ctx, 2, card.ID, domain.CardUpdate{Note: &note}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign update err = %v", err)
	}
	if err := svc.Delete(ctx, 2, card.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign delete err = %v", err)
	}
	if err := svc.Delete(ctx, 1, card.ID); err != nil {
		t.Errorf("delete: %v", err)
	}
	if err := svc.Delete(ctx, 1, card.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete err = %v", err)
	}
}
