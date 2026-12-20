package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// CardService implements card usecases (F3).
type CardService struct {
	decks port.DeckRepository
	cards port.CardRepository
	clock port.Clock
}

// NewCardService creates a CardService.
func NewCardService(decks port.DeckRepository, cards port.CardRepository, clock port.Clock) *CardService {
	return &CardService{decks: decks, cards: cards, clock: clock}
}

// Add validates and stores a new card in the deck. Duplicate words within
// the deck (case/whitespace-insensitive) are rejected with ErrDuplicate.
func (s *CardService) Add(ctx context.Context, userID, deckID int64, word, translation, example, note string) (domain.Card, error) {
	if _, err := s.decks.Get(ctx, userID, deckID); err != nil {
		return domain.Card{}, err
	}
	now := s.clock.Now()
	sched := domain.NewCardSchedule(now)
	card := domain.Card{
		UserID:       userID,
		DeckID:       deckID,
		Word:         strings.TrimSpace(word),
		Translation:  strings.TrimSpace(translation),
		Example:      strings.TrimSpace(example),
		Note:         strings.TrimSpace(note),
		Status:       sched.Status,
		Box:          sched.Box,
		NextReviewAt: sched.NextReviewAt,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := card.Validate(); err != nil {
		return domain.Card{}, err
	}
	if err := s.checkDuplicate(ctx, userID, deckID, card.Word); err != nil {
		return domain.Card{}, err
	}
	if err := s.cards.Create(ctx, &card); err != nil {
		return domain.Card{}, err
	}
	return card, nil
}

// List returns cards of a deck with optional search by word/translation.
func (s *CardService) List(ctx context.Context, userID, deckID int64, query string) ([]domain.Card, error) {
	if _, err := s.decks.Get(ctx, userID, deckID); err != nil {
		return nil, err
	}
	return s.cards.ListByDeck(ctx, userID, deckID, query)
}

// Update edits card content and/or moves it to another deck of the same
// learning language.
func (s *CardService) Update(ctx context.Context, userID, cardID int64, upd domain.CardUpdate) (domain.Card, error) {
	card, err := s.cards.Get(ctx, userID, cardID)
	if err != nil {
		return domain.Card{}, err
	}

	finalDeck := card.DeckID
	if upd.DeckID != nil && *upd.DeckID != card.DeckID {
		src, err := s.decks.Get(ctx, userID, card.DeckID)
		if err != nil {
			return domain.Card{}, err
		}
		dst, err := s.decks.Get(ctx, userID, *upd.DeckID)
		if err != nil {
			return domain.Card{}, err
		}
		if src.Language != dst.Language {
			return domain.Card{}, fmt.Errorf(
				"%w: cards can only be moved between decks of the same language", domain.ErrValidation)
		}
		finalDeck = *upd.DeckID
	}

	finalWord := card.Word
	if upd.Word != nil {
		finalWord = strings.TrimSpace(*upd.Word)
	}
	// A duplicate check is only needed when the word or the deck changes;
	// an untouched card cannot introduce a conflict by itself.
	changed := finalDeck != card.DeckID ||
		domain.NormalizeWord(finalWord) != domain.NormalizeWord(card.Word)
	if changed {
		if err := s.checkDuplicate(ctx, userID, finalDeck, finalWord); err != nil {
			return domain.Card{}, err
		}
	}

	// Validate the resulting card before touching storage.
	result := card
	result.DeckID = finalDeck
	result.Word = finalWord
	if upd.Translation != nil {
		result.Translation = strings.TrimSpace(*upd.Translation)
	}
	if upd.Example != nil {
		result.Example = strings.TrimSpace(*upd.Example)
	}
	if upd.Note != nil {
		result.Note = strings.TrimSpace(*upd.Note)
	}
	if err := result.Validate(); err != nil {
		return domain.Card{}, err
	}

	if err := s.cards.Update(ctx, userID, cardID, upd, s.clock.Now()); err != nil {
		return domain.Card{}, err
	}
	return s.cards.Get(ctx, userID, cardID)
}

// Delete removes a card.
func (s *CardService) Delete(ctx context.Context, userID, cardID int64) error {
	return s.cards.Delete(ctx, userID, cardID)
}

// checkDuplicate rejects a word that already exists in the deck.
func (s *CardService) checkDuplicate(ctx context.Context, userID, deckID int64, word string) error {
	n, err := s.cards.CountWord(ctx, userID, deckID, domain.NormalizeWord(word))
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: word %q already exists in this deck", domain.ErrDuplicate, strings.TrimSpace(word))
	}
	return nil
}
