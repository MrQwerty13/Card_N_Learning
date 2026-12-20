package usecase

import (
	"context"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// DeckService implements deck usecases (F2).
type DeckService struct {
	decks port.DeckRepository
	cards port.CardRepository
	clock port.Clock
}

// NewDeckService creates a DeckService.
func NewDeckService(decks port.DeckRepository, cards port.CardRepository, clock port.Clock) *DeckService {
	return &DeckService{decks: decks, cards: cards, clock: clock}
}

// Create validates and stores a new deck.
func (s *DeckService) Create(ctx context.Context, userID int64, title string, lang domain.Language) (domain.Deck, error) {
	now := s.clock.Now()
	deck := domain.Deck{
		UserID:    userID,
		Title:     strings.TrimSpace(title),
		Language:  lang,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := deck.Validate(); err != nil {
		return domain.Deck{}, err
	}
	if err := s.decks.Create(ctx, &deck); err != nil {
		return domain.Deck{}, err
	}
	return deck, nil
}

// List returns all decks of the user with counters.
func (s *DeckService) List(ctx context.Context, userID int64) ([]domain.DeckWithCounts, error) {
	return s.decks.List(ctx, userID, s.clock.Now())
}

// Rename changes the deck title.
func (s *DeckService) Rename(ctx context.Context, userID, deckID int64, title string) error {
	title = strings.TrimSpace(title)
	if err := domain.ValidateTitle(title); err != nil {
		return err
	}
	return s.decks.Update(ctx, userID, deckID, domain.DeckUpdate{Title: &title}, s.clock.Now())
}

// Delete removes a deck together with its cards (foreign keys cascade).
func (s *DeckService) Delete(ctx context.Context, userID, deckID int64) error {
	return s.decks.Delete(ctx, userID, deckID)
}
