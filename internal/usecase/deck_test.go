package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func newDeckService() (*DeckService, *fakeDecks, *fakeCards, *fakeClock) {
	decks := newFakeDecks()
	cards := newFakeCards()
	clock := &fakeClock{t: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	return NewDeckService(decks, cards, clock), decks, cards, clock
}

func TestDeckCreateAndList(t *testing.T) {
	ctx := context.Background()
	svc, _, _, clock := newDeckService()

	deck, err := svc.Create(ctx, 1, "  Путешествия ", domain.LangFR)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if deck.Title != "Путешествия" {
		t.Errorf("title = %q (must be trimmed)", deck.Title)
	}
	if !deck.CreatedAt.Equal(clock.Now()) {
		t.Errorf("CreatedAt = %v, want %v", deck.CreatedAt, clock.Now())
	}

	list, err := svc.List(ctx, 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %d, %v", len(list), err)
	}
}

func TestDeckCreateValidation(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newDeckService()

	if _, err := svc.Create(ctx, 1, "   ", domain.LangEN); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty title err = %v", err)
	}
	if _, err := svc.Create(ctx, 1, "ok", domain.Language("es")); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("bad language err = %v", err)
	}
	long := strings.Repeat("ы", domain.MaxTitleLen+1)
	if _, err := svc.Create(ctx, 1, long, domain.LangEN); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("long title err = %v", err)
	}
}

func TestDeckRenameAndDelete(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newDeckService()

	deck, err := svc.Create(ctx, 1, "Old", domain.LangDE)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Rename(ctx, 1, deck.ID, " New "); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	got, err := svc.List(ctx, 1)
	if err != nil || got[0].Title != "New" {
		t.Errorf("after rename = %+v, %v", got, err)
	}
	if err := svc.Rename(ctx, 1, deck.ID, "  "); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty rename err = %v", err)
	}
	if err := svc.Rename(ctx, 2, deck.ID, "X"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign rename err = %v", err)
	}
	if err := svc.Delete(ctx, 1, deck.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := svc.Delete(ctx, 1, deck.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second Delete err = %v", err)
	}
}
