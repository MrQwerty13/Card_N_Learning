package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	// BackupFormat identifies the export file.
	BackupFormat = "cards_n_learning"
	// BackupVersion is the current export schema version.
	BackupVersion = 1
	// MaxBackupCards caps the number of cards in one import file.
	MaxBackupCards = 50000
)

// Backup is the export file: decks with cards (full Leitner schedule)
// and review history referenced by per-file card refs.
type Backup struct {
	Format     string         `json:"format"`
	Version    int            `json:"version"`
	ExportedAt time.Time      `json:"exported_at"`
	Decks      []BackupDeck   `json:"decks"`
	Reviews    []BackupReview `json:"reviews,omitempty"`
}

// BackupDeck is one deck inside a backup file.
type BackupDeck struct {
	Title    string       `json:"title"`
	Language Language     `json:"language"`
	Cards    []BackupCard `json:"cards"`
}

// BackupCard is one card inside a backup file. Ref is a unique integer
// used by reviews to point at this card without knowing database ids.
type BackupCard struct {
	Ref          int        `json:"ref"`
	Word         string     `json:"word"`
	Translation  string     `json:"translation"`
	Example      string     `json:"example,omitempty"`
	Note         string     `json:"note,omitempty"`
	Status       CardStatus `json:"status"`
	Box          int        `json:"box"`
	NextReviewAt time.Time  `json:"next_review_at"`
	CreatedAt    time.Time  `json:"created_at,omitempty"`
	UpdatedAt    time.Time  `json:"updated_at,omitempty"`
}

// BackupReview is one answer from the review history.
type BackupReview struct {
	CardRef    int          `json:"card_ref"`
	Result     ReviewResult `json:"result"`
	Mode       StudyMode    `json:"mode"`
	Direction  Direction    `json:"direction"`
	ResponseMS int64        `json:"response_ms,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
}

// Validate checks the whole file before anything is written.
func (b *Backup) Validate() error {
	if b.Format != BackupFormat {
		return fmt.Errorf("%w: unknown format %q (want %q)",
			ErrValidation, b.Format, BackupFormat)
	}
	if b.Version != BackupVersion {
		return fmt.Errorf("%w: unsupported version %d (want %d)",
			ErrValidation, b.Version, BackupVersion)
	}

	total := 0
	refs := make(map[int]bool)
	deckKeys := make(map[string]bool, len(b.Decks))
	for di, d := range b.Decks {
		deck := Deck{Title: d.Title, Language: d.Language}
		if err := deck.Validate(); err != nil {
			return fmt.Errorf("%w: deck %d (%q): %s",
				ErrValidation, di+1, strings.TrimSpace(d.Title), err.Error())
		}
		key := string(d.Language) + "\x00" + d.Title
		if deckKeys[key] {
			return fmt.Errorf("%w: deck %d duplicates deck %q",
				ErrValidation, di+1, d.Title)
		}
		deckKeys[key] = true

		words := make(map[string]bool, len(d.Cards))
		for ci, c := range d.Cards {
			card := Card{
				Word: c.Word, Translation: c.Translation,
				Example: c.Example, Note: c.Note,
				Status: c.Status, Box: c.Box,
			}
			if err := card.Validate(); err != nil {
				return fmt.Errorf("%w: deck %q card %d: %s",
					ErrValidation, d.Title, ci+1, err.Error())
			}
			if c.Ref <= 0 {
				return fmt.Errorf("%w: deck %q card %d: ref must be a positive integer",
					ErrValidation, d.Title, ci+1)
			}
			if refs[c.Ref] {
				return fmt.Errorf("%w: ref %d is used more than once", ErrValidation, c.Ref)
			}
			refs[c.Ref] = true
			norm := NormalizeWord(c.Word)
			if words[norm] {
				return fmt.Errorf("%w: deck %q repeats word %q",
					ErrValidation, d.Title, strings.TrimSpace(c.Word))
			}
			words[norm] = true
			total++
			if total > MaxBackupCards {
				return fmt.Errorf("%w: more than %d cards in one file",
					ErrValidation, MaxBackupCards)
			}
		}
	}

	for ri, r := range b.Reviews {
		if err := ValidateAnswer(r.Result, r.Mode, r.Direction); err != nil {
			return fmt.Errorf("%w: review %d: %s", ErrValidation, ri+1, err.Error())
		}
		if !refs[r.CardRef] {
			return fmt.Errorf("%w: review %d points at unknown ref %d",
				ErrValidation, ri+1, r.CardRef)
		}
	}
	return nil
}
