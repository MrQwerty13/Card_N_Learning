package usecase

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// ParsedLine is one line of pasted import text after parsing.
type ParsedLine struct {
	Word           string
	Translation    string
	HasTranslation bool
	// LineNo is the 1-based line number in the original text (for messages).
	LineNo int
}

// ImportRow is a row of the import preview shown to the user.
type ImportRow struct {
	Word           string
	Translation    string
	HasTranslation bool
	// Selected controls whether the row will be saved (UI checkbox).
	Selected bool
	// Duplicate marks words that already exist in the deck or repeat
	// within the pasted batch; duplicates are unchecked by default.
	Duplicate bool
	// Error carries a human-readable problem (e.g. auto-translation failed).
	Error string
}

// CommitRow is a row confirmed by the user for saving.
type CommitRow struct {
	Word        string
	Translation string
}

// ParseImportLines parses pasted text into word/translation pairs.
//
// Supported formats, one entry per line:
//   - word                     (translation must be auto-translated later)
//   - word - translation       (separator is " - " with spaces)
//   - word;translation         (separator is ";", spaces around are trimmed)
//
// Empty lines are skipped, surrounding whitespace is trimmed, and the
// " - " separator is only recognised with surrounding spaces so that
// hyphenated words ("take-off") stay intact.
func ParseImportLines(text string) ([]ParsedLine, error) {
	lines := strings.Split(text, "\n")
	out := make([]ParsedLine, 0, len(lines))
	for i, raw := range lines {
		raw = strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if raw == "" {
			continue
		}
		if len(out) >= domain.MaxImportLines {
			return nil, fmt.Errorf("%w: no more than %d lines per import",
				domain.ErrValidation, domain.MaxImportLines)
		}

		word, trans := raw, ""
		hasTrans := false
		if idx := strings.Index(raw, ";"); idx >= 0 {
			word, trans = raw[:idx], raw[idx+1:]
			hasTrans = true
		} else if idx := strings.Index(raw, " - "); idx >= 0 {
			word, trans = raw[:idx], raw[idx+3:]
			hasTrans = true
		}
		word = collapseSpace(word)
		trans = collapseSpace(trans)
		if hasTrans && trans == "" {
			// "word;" with nothing after it: treat as a missing translation.
			hasTrans = false
		}
		if word == "" {
			// A separator with no word (e.g. "; value") — nothing to import.
			continue
		}
		out = append(out, ParsedLine{
			Word: word, Translation: trans, HasTranslation: hasTrans, LineNo: i + 1,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no words found in the text", domain.ErrValidation)
	}
	return out, nil
}

// collapseSpace trims the text and collapses any run of whitespace into
// single spaces ("  a   b  " → "a b").
func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// ImportService implements the quick-import usecase (F4).
type ImportService struct {
	decks     port.DeckRepository
	cards     port.CardRepository
	translate *TranslateService
	clock     port.Clock
	// translateConcurrency limits parallel provider calls during preview.
	translateConcurrency int
}

// NewImportService creates an ImportService.
func NewImportService(decks port.DeckRepository, cards port.CardRepository, translate *TranslateService, clock port.Clock) *ImportService {
	return &ImportService{
		decks: decks, cards: cards, translate: translate, clock: clock,
		translateConcurrency: 4,
	}
}

// Preview parses the pasted text, auto-translates lines without a
// translation and marks duplicates. Nothing is saved.
func (s *ImportService) Preview(ctx context.Context, userID, deckID int64, text string) ([]ImportRow, error) {
	deck, err := s.decks.Get(ctx, userID, deckID)
	if err != nil {
		return nil, err
	}
	parsed, err := ParseImportLines(text)
	if err != nil {
		return nil, err
	}

	rows := make([]ImportRow, len(parsed))
	for i, p := range parsed {
		rows[i] = ImportRow{
			Word:           p.Word,
			Translation:    p.Translation,
			HasTranslation: p.HasTranslation,
			Selected:       true,
		}
	}

	// Auto-translate lines that have no translation yet (best effort:
	// failures leave the row editable, marked with an error message).
	if s.translate != nil {
		s.autoTranslate(ctx, deck.Language, rows)
	}

	// Mark duplicates: within the batch and against the existing deck.
	seen := make(map[string]int, len(rows)) // normalized word → first row index
	for i := range rows {
		norm := domain.NormalizeWord(rows[i].Word)
		if first, ok := seen[norm]; ok {
			rows[i].Duplicate = true
			rows[i].Selected = false
			rows[first].Duplicate = true
		} else {
			seen[norm] = i
		}
	}
	for norm, idx := range seen {
		n, err := s.cards.CountWord(ctx, userID, deckID, norm)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			rows[idx].Duplicate = true
			rows[idx].Selected = false
		}
	}
	return rows, nil
}

// autoTranslate fills missing translations with bounded parallelism.
func (s *ImportService) autoTranslate(ctx context.Context, lang domain.Language, rows []ImportRow) {
	sem := make(chan struct{}, s.translateConcurrency)
	var wg sync.WaitGroup
	for i := range rows {
		if rows[i].HasTranslation || strings.TrimSpace(rows[i].Translation) != "" {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			tr, _, err := s.translate.Translate(ctx, rows[i].Word, lang, domain.LangRU)
			if err != nil {
				rows[i].Error = "не удалось перевести — введите перевод вручную"
				return
			}
			rows[i].Translation = tr.Text
			rows[i].HasTranslation = true
		}(i)
	}
	wg.Wait()
}

// Commit saves the confirmed rows in one transaction.
func (s *ImportService) Commit(ctx context.Context, userID, deckID int64, rows []CommitRow) (int, error) {
	if _, err := s.decks.Get(ctx, userID, deckID); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("%w: nothing to import", domain.ErrValidation)
	}
	if len(rows) > domain.MaxImportLines {
		return 0, fmt.Errorf("%w: no more than %d lines per import",
			domain.ErrValidation, domain.MaxImportLines)
	}

	now := s.clock.Now()
	cards := make([]domain.Card, len(rows))
	seen := make(map[string]int, len(rows))
	for i, r := range rows {
		word := strings.TrimSpace(r.Word)
		trans := strings.TrimSpace(r.Translation)
		if word == "" || trans == "" {
			return 0, fmt.Errorf("%w: row %d: word and translation are required",
				domain.ErrValidation, i+1)
		}
		norm := domain.NormalizeWord(word)
		if first, ok := seen[norm]; ok {
			return 0, fmt.Errorf("%w: row %d repeats row %d (%q)",
				domain.ErrDuplicate, i+1, first+1, word)
		}
		seen[norm] = i
		n, err := s.cards.CountWord(ctx, userID, deckID, norm)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return 0, fmt.Errorf("%w: word %q already exists in this deck",
				domain.ErrDuplicate, word)
		}

		sched := domain.NewCardSchedule(now)
		cards[i] = domain.Card{
			UserID:       userID,
			DeckID:       deckID,
			Word:         word,
			Translation:  trans,
			Status:       sched.Status,
			Box:          sched.Box,
			NextReviewAt: sched.NextReviewAt,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := cards[i].Validate(); err != nil {
			return 0, fmt.Errorf("%w: row %d: %v", domain.ErrValidation, i+1, err)
		}
	}
	if err := s.cards.CreateBatch(ctx, cards); err != nil {
		return 0, err
	}
	return len(cards), nil
}
