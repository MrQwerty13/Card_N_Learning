package domain

import (
	"fmt"
	"strings"
	"time"
)

// Field length limits (validation lives in the domain layer).
const (
	MaxTitleLen    = 100
	MaxWordLen     = 200
	MaxTransLen    = 500
	MaxExampleLen  = 1000
	MaxNoteLen     = 1000
	MaxImportLines = 200
)

// Deck is a user-owned stack of cards in one learning language.
type Deck struct {
	ID        int64
	UserID    int64
	Title     string
	Language  Language
	CreatedAt time.Time
	UpdatedAt time.Time
}

// DeckWithCounts is a deck enriched with counters for the list screen.
type DeckWithCounts struct {
	Deck
	CardCount int
	DueCount  int
}

// ValidateTitle checks a deck title coming from the outside world.
func ValidateTitle(title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("%w: deck title must not be empty", ErrValidation)
	}
	if len([]rune(title)) > MaxTitleLen {
		return fmt.Errorf("%w: deck title is longer than %d characters", ErrValidation, MaxTitleLen)
	}
	return nil
}

// Validate checks deck fields (does not touch storage-level rules).
func (d Deck) Validate() error {
	if err := ValidateTitle(d.Title); err != nil {
		return err
	}
	if !d.Language.ValidStudy() {
		return fmt.Errorf("%w: unsupported deck language %q", ErrValidation, d.Language)
	}
	return nil
}

// DeckUpdate carries the mutable fields of a deck; nil means "keep current".
type DeckUpdate struct {
	Title *string
}

// Card is a single vocabulary card.
type Card struct {
	ID           int64
	UserID       int64
	DeckID       int64
	Word         string
	Translation  string
	Example      string
	Note         string
	Status       CardStatus
	Box          int
	NextReviewAt time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Validate checks card fields (does not touch storage-level rules).
func (c Card) Validate() error {
	if strings.TrimSpace(c.Word) == "" {
		return fmt.Errorf("%w: word must not be empty", ErrValidation)
	}
	if len([]rune(c.Word)) > MaxWordLen {
		return fmt.Errorf("%w: word is longer than %d characters", ErrValidation, MaxWordLen)
	}
	if strings.TrimSpace(c.Translation) == "" {
		return fmt.Errorf("%w: translation must not be empty", ErrValidation)
	}
	if len([]rune(c.Translation)) > MaxTransLen {
		return fmt.Errorf("%w: translation is longer than %d characters", ErrValidation, MaxTransLen)
	}
	if len([]rune(c.Example)) > MaxExampleLen {
		return fmt.Errorf("%w: example is longer than %d characters", ErrValidation, MaxExampleLen)
	}
	if len([]rune(c.Note)) > MaxNoteLen {
		return fmt.Errorf("%w: note is longer than %d characters", ErrValidation, MaxNoteLen)
	}
	if c.Box < 1 || c.Box > MaxBox {
		return fmt.Errorf("%w: box must be between 1 and %d", ErrValidation, MaxBox)
	}
	if !c.Status.Valid() {
		return fmt.Errorf("%w: unknown card status %q", ErrValidation, c.Status)
	}
	return nil
}

// CardUpdate carries the mutable fields of a card; nil means "keep current".
type CardUpdate struct {
	DeckID      *int64
	Word        *string
	Translation *string
	Example     *string
	Note        *string
}

// NormalizeWord lowercases and collapses whitespace so that the same word
// typed differently compares equal ("  Grüße " → "grüße").
func NormalizeWord(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// NormalizeCacheKey prepares a translation source text for cache lookups.
func NormalizeCacheKey(s string) string {
	return NormalizeWord(s)
}
