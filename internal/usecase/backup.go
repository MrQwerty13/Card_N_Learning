package usecase

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// Import modes for backup files.
const (
	ImportMerge   = "merge"   // add missing decks/cards, keep existing
	ImportReplace = "replace" // wipe current data and restore from file
)

// ImportResult reports what an import did.
type ImportResult struct {
	DecksCreated    int `json:"decks_created"`
	DecksMerged     int `json:"decks_merged"`
	CardsCreated    int `json:"cards_created"`
	CardsSkipped    int `json:"cards_skipped"`
	ReviewsImported int `json:"reviews_imported"`
}

// BackupService exports and imports decks, cards and review history.
type BackupService struct {
	decks   port.DeckRepository
	cards   port.CardRepository
	reviews port.ReviewRepository
	clock   port.Clock
}

// NewBackupService creates a BackupService.
func NewBackupService(decks port.DeckRepository, cards port.CardRepository,
	reviews port.ReviewRepository, clock port.Clock) *BackupService {
	return &BackupService{decks: decks, cards: cards, reviews: reviews, clock: clock}
}

// Export builds the full backup document for the user.
func (s *BackupService) Export(ctx context.Context, userID int64) (domain.Backup, error) {
	now := s.clock.Now()
	deckList, err := s.decks.List(ctx, userID, now)
	if err != nil {
		return domain.Backup{}, err
	}
	allCards, err := s.cards.ListAll(ctx, userID)
	if err != nil {
		return domain.Backup{}, err
	}
	// Reviews since the zero time = the full history (RFC3339 sorts after
	// year 0001 lexicographically).
	allReviews, err := s.reviews.Since(ctx, userID, time.Time{})
	if err != nil {
		return domain.Backup{}, err
	}

	byDeck := make(map[int64][]domain.Card, len(deckList))
	for _, c := range allCards {
		byDeck[c.DeckID] = append(byDeck[c.DeckID], c)
	}

	refOf := make(map[int64]int, len(allCards))
	nextRef := 1
	out := domain.Backup{
		Format:     domain.BackupFormat,
		Version:    domain.BackupVersion,
		ExportedAt: now,
		Decks:      make([]domain.BackupDeck, 0, len(deckList)),
	}
	for _, d := range deckList {
		bd := domain.BackupDeck{Title: d.Title, Language: d.Language}
		cards := byDeck[d.ID]
		// Stable order for reproducible files.
		sortCardsByID(cards)
		for _, c := range cards {
			refOf[c.ID] = nextRef
			bd.Cards = append(bd.Cards, domain.BackupCard{
				Ref: nextRef, Word: c.Word, Translation: c.Translation,
				Example: c.Example, Note: c.Note,
				Status: c.Status, Box: c.Box, NextReviewAt: c.NextReviewAt,
				CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
			})
			nextRef++
		}
		out.Decks = append(out.Decks, bd)
	}

	for _, r := range allReviews {
		ref, ok := refOf[r.CardID]
		if !ok {
			continue
		}
		out.Reviews = append(out.Reviews, domain.BackupReview{
			CardRef: ref, Result: r.Result, Mode: r.Mode, Direction: r.Direction,
			ResponseMS: r.ResponseMS, CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

// Import restores a backup. merge adds missing decks/cards and skips
// duplicates; replace removes all current data first (decks are deleted
// only after the file content was written successfully).
func (s *BackupService) Import(ctx context.Context, userID int64, b domain.Backup, mode string) (ImportResult, error) {
	if mode != ImportMerge && mode != ImportReplace {
		return ImportResult{}, fmt.Errorf("%w: unknown import mode %q",
			domain.ErrValidation, mode)
	}
	if err := b.Validate(); err != nil {
		return ImportResult{}, err
	}

	// Snapshot current state before writing anything.
	current, err := s.decks.List(ctx, userID, s.clock.Now())
	if err != nil {
		return ImportResult{}, err
	}
	existing := make(map[string]int64, len(current)) // language\x00title → id
	oldIDs := make([]int64, 0, len(current))
	for _, d := range current {
		existing[string(d.Language)+"\x00"+d.Title] = d.ID
		oldIDs = append(oldIDs, d.ID)
	}

	if mode == ImportReplace {
		return s.importReplace(ctx, userID, b, oldIDs)
	}
	return s.importMerge(ctx, userID, b, existing)
}

// importReplace writes the file content as brand-new decks, then deletes
// the pre-existing ones. If writing fails, created decks are removed so
// the old data stays untouched.
func (s *BackupService) importReplace(ctx context.Context, userID int64, b domain.Backup,
	oldIDs []int64) (ImportResult, error) {
	var res ImportResult
	created := make([]int64, 0, len(b.Decks))
	cleanup := func() {
		for _, id := range created {
			_ = s.decks.Delete(ctx, userID, id)
		}
	}

	refMap := make(map[int]int64)
	for _, bd := range b.Decks {
		deck, err := s.writeDeck(ctx, userID, bd, nil, &res, refMap)
		if err != nil {
			cleanup()
			return ImportResult{}, err
		}
		created = append(created, deck.ID)
	}

	// Old decks are deleted only now: the file content is fully written,
	// so a failed write never leaves the user without data.
	for _, id := range oldIDs {
		if err := s.decks.Delete(ctx, userID, id); err != nil {
			return res, err
		}
	}
	if err := s.writeReviews(ctx, userID, b.Reviews, refMap, &res); err != nil {
		return res, err
	}
	return res, nil
}

// importMerge matches decks by title+language and cards by normalized
// word; duplicates are skipped, reviews only follow newly created cards.
func (s *BackupService) importMerge(ctx context.Context, userID int64, b domain.Backup,
	existing map[string]int64) (ImportResult, error) {
	var res ImportResult
	refMap := make(map[int]int64)
	for _, bd := range b.Decks {
		if _, err := s.writeDeck(ctx, userID, bd, existing, &res, refMap); err != nil {
			return res, err
		}
	}
	if err := s.writeReviews(ctx, userID, b.Reviews, refMap, &res); err != nil {
		return res, err
	}
	return res, nil
}

// writeDeck creates (or matches in merge mode) one deck and its cards.
func (s *BackupService) writeDeck(ctx context.Context, userID int64, bd domain.BackupDeck,
	existing map[string]int64, res *ImportResult, refMap map[int]int64) (domain.Deck, error) {
	now := s.clock.Now()
	key := string(bd.Language) + "\x00" + bd.Title

	var deck domain.Deck
	deckID, matched := existing[key]
	if matched {
		deck = domain.Deck{ID: deckID, UserID: userID, Title: bd.Title, Language: bd.Language}
		res.DecksMerged++
	} else {
		deck = domain.Deck{
			UserID: userID, Title: bd.Title, Language: bd.Language,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := s.decks.Create(ctx, &deck); err != nil {
			return domain.Deck{}, err
		}
		res.DecksCreated++
	}

	// Existing words in the target deck (merge skip logic).
	skip := make(map[string]bool)
	if matched {
		inDeck, err := s.cards.ListByDeck(ctx, userID, deck.ID, "")
		if err != nil {
			return domain.Deck{}, err
		}
		for _, c := range inDeck {
			skip[domain.NormalizeWord(c.Word)] = true
		}
	}

	batch := make([]domain.Card, 0, len(bd.Cards))
	batchRefs := make([]int, 0, len(bd.Cards))
	for _, bc := range bd.Cards {
		norm := domain.NormalizeWord(bc.Word)
		if skip[norm] {
			res.CardsSkipped++
			continue
		}
		skip[norm] = true // file-level duplicates are caught by Validate
		created := bc.CreatedAt
		if created.IsZero() {
			created = now
		}
		updated := bc.UpdatedAt
		if updated.IsZero() {
			updated = created
		}
		next := bc.NextReviewAt
		if next.IsZero() {
			next = now
		}
		batch = append(batch, domain.Card{
			UserID: userID, DeckID: deck.ID,
			Word: bc.Word, Translation: bc.Translation,
			Example: bc.Example, Note: bc.Note,
			Status: bc.Status, Box: bc.Box, NextReviewAt: next,
			CreatedAt: created, UpdatedAt: updated,
		})
		batchRefs = append(batchRefs, bc.Ref)
	}
	if len(batch) > 0 {
		if err := s.cards.CreateBatch(ctx, batch); err != nil {
			return domain.Deck{}, err
		}
		for i := range batch {
			refMap[batchRefs[i]] = batch[i].ID
		}
		res.CardsCreated += len(batch)
	}
	return deck, nil
}

// writeReviews inserts review rows whose card refs were imported.
func (s *BackupService) writeReviews(ctx context.Context, userID int64,
	reviews []domain.BackupReview, refMap map[int]int64, res *ImportResult) error {
	if len(reviews) == 0 {
		return nil
	}
	now := s.clock.Now()
	out := make([]domain.Review, 0, len(reviews))
	for _, br := range reviews {
		cardID, ok := refMap[br.CardRef]
		if !ok {
			continue // card was skipped as a duplicate — keep its old history
		}
		created := br.CreatedAt
		if created.IsZero() {
			created = now
		}
		out = append(out, domain.Review{
			UserID: userID, CardID: cardID,
			Result: br.Result, Mode: br.Mode, Direction: br.Direction,
			ResponseMS: br.ResponseMS, CreatedAt: created,
		})
	}
	if len(out) == 0 {
		return nil
	}
	if err := s.reviews.AddBatch(ctx, out); err != nil {
		return err
	}
	res.ReviewsImported = len(out)
	return nil
}

func sortCardsByID(cards []domain.Card) {
	sort.Slice(cards, func(i, j int) bool { return cards[i].ID < cards[j].ID })
}
