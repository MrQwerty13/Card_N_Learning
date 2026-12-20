package usecase

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// Session scopes: which cards a study session draws from.
const (
	ScopeDeck = "deck" // one deck (DeckID required)
	ScopeAll  = "all"  // every deck of the user
	ScopeDue  = "due"  // cards due now, most overdue first (DeckID optional filter)
)

// QueueOptions describes a study session request.
type QueueOptions struct {
	DeckID    int64
	Scope     string
	Limit     int
	Shuffle   bool
	Mode      domain.StudyMode // when mode=choice, each card gets options
	Direction domain.Direction // determines how options are built
}

// QueueItem is one card of the session, optionally with answer options.
type QueueItem struct {
	Card    domain.Card
	Options []string // only for mode=choice; already shuffled
}

// Answer is one submitted result.
type Answer struct {
	CardID     int64
	Result     domain.ReviewResult
	Mode       domain.StudyMode
	Direction  domain.Direction
	ResponseMS int64
}

// AppliedSchedule reports the new Leitner schedule after an answer.
type AppliedSchedule struct {
	CardID       int64
	Box          int
	Status       domain.CardStatus
	NextReviewAt time.Time
}

// StudyService implements the study usecases (F6 backend, F7).
type StudyService struct {
	decks   port.DeckRepository
	cards   port.CardRepository
	reviews port.ReviewRepository
	clock   port.Clock
}

// NewStudyService creates a StudyService.
func NewStudyService(decks port.DeckRepository, cards port.CardRepository, reviews port.ReviewRepository, clock port.Clock) *StudyService {
	return &StudyService{decks: decks, cards: cards, reviews: reviews, clock: clock}
}

// Queue builds the card list for a session.
func (s *StudyService) Queue(ctx context.Context, userID int64, opts QueueOptions) ([]QueueItem, error) {
	if err := validateQueueOptions(opts); err != nil {
		return nil, err
	}
	now := s.clock.Now()

	var cards []domain.Card
	var err error
	switch opts.Scope {
	case ScopeDeck:
		if _, err := s.decks.Get(ctx, userID, opts.DeckID); err != nil {
			return nil, err
		}
		cards, err = s.cards.ListByDeck(ctx, userID, opts.DeckID, "")
	case ScopeAll:
		cards, err = s.cards.ListAll(ctx, userID)
	case ScopeDue:
		var deckIDs []int64
		if opts.DeckID > 0 {
			if _, err := s.decks.Get(ctx, userID, opts.DeckID); err != nil {
				return nil, err
			}
			deckIDs = []int64{opts.DeckID}
		}
		cards, err = s.cards.Due(ctx, userID, deckIDs, now, 0)
	}
	if err != nil {
		return nil, err
	}

	// Limit is applied before shuffling so that scope=due with a limit
	// keeps the most overdue cards (F7).
	if opts.Limit > 0 && len(cards) > opts.Limit {
		cards = cards[:opts.Limit]
	}
	if opts.Shuffle {
		rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	}

	items := make([]QueueItem, len(cards))
	for i, c := range cards {
		items[i] = QueueItem{Card: c}
	}

	if opts.Mode == domain.ModeChoice {
		if len(items) < 4 {
			return nil, fmt.Errorf(
				"%w: choice mode needs at least 4 cards, this session has %d",
				domain.ErrValidation, len(items))
		}
		if err := s.attachOptions(ctx, userID, items, opts.Direction); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// attachOptions fills every item with 4 shuffled answer options: the
// correct answer plus three wrong ones taken from the same deck when
// possible, otherwise from the whole vocabulary.
func (s *StudyService) attachOptions(ctx context.Context, userID int64, items []QueueItem, dir domain.Direction) error {
	// The direction decides which field is the answer: forward asks for
	// the russian translation, reverse asks for the foreign word.
	value := func(c domain.Card) string {
		if dir == domain.DirectionReverse {
			return c.Word
		}
		return c.Translation
	}

	poolsByDeck := map[int64][]domain.Card{}
	var all []domain.Card
	allLoaded := false

	for i := range items {
		correct := value(items[i].Card)

		pool, ok := poolsByDeck[items[i].Card.DeckID]
		if !ok {
			var err error
			pool, err = s.cards.ListByDeck(ctx, userID, items[i].Card.DeckID, "")
			if err != nil {
				return err
			}
			poolsByDeck[items[i].Card.DeckID] = pool
		}

		opts := pickOptions(pool, items[i].Card.ID, correct, value, 4)
		if len(opts) < 4 && !allLoaded {
			var err error
			all, err = s.cards.ListAll(ctx, userID)
			if err != nil {
				return err
			}
			allLoaded = true
		}
		if len(opts) < 4 {
			opts = pickOptions(append(append([]domain.Card{}, pool...), all...), items[i].Card.ID, correct, value, 4)
		}
		if len(opts) < 4 {
			return fmt.Errorf(
				"%w: not enough distinct cards for the choice mode (found %d of 4 options)",
				domain.ErrValidation, len(opts))
		}
		rand.Shuffle(len(opts), func(a, b int) { opts[a], opts[b] = opts[b], opts[a] })
		items[i].Options = opts
	}
	return nil
}

// pickOptions returns up to count distinct values: the correct one first,
// then wrong ones from the given pool (the card itself is skipped).
func pickOptions(pool []domain.Card, selfID int64, correct string, value func(domain.Card) string, count int) []string {
	seen := map[string]bool{normalizeOption(correct): true}
	out := []string{correct}
	for _, c := range pool {
		if len(out) >= count {
			break
		}
		if c.ID == selfID {
			continue
		}
		v := strings.TrimSpace(value(c))
		norm := normalizeOption(v)
		if v == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, v)
	}
	return out
}

func normalizeOption(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// SubmitAnswers validates and applies a batch of answers: each answer
// advances the Leitner schedule and is recorded in the review history.
func (s *StudyService) SubmitAnswers(ctx context.Context, userID int64, answers []Answer) ([]AppliedSchedule, error) {
	if len(answers) == 0 {
		return nil, fmt.Errorf("%w: no answers submitted", domain.ErrValidation)
	}
	if len(answers) > domain.MaxImportLines {
		return nil, fmt.Errorf("%w: too many answers in one request", domain.ErrValidation)
	}

	// Phase 1: validate everything and load the cards before mutating.
	now := s.clock.Now()
	loaded := make([]domain.Card, len(answers))
	seen := map[int64]bool{}
	for i, a := range answers {
		if err := domain.ValidateAnswer(a.Result, a.Mode, a.Direction); err != nil {
			return nil, fmt.Errorf("%w: answer %d: %v", domain.ErrValidation, i+1, err)
		}
		if a.ResponseMS < 0 {
			return nil, fmt.Errorf("%w: answer %d: response_ms must not be negative", domain.ErrValidation, i+1)
		}
		if seen[a.CardID] {
			return nil, fmt.Errorf("%w: answer %d: card %d is answered twice in one request", domain.ErrValidation, i+1, a.CardID)
		}
		seen[a.CardID] = true
		card, err := s.cards.Get(ctx, userID, a.CardID)
		if err != nil {
			return nil, fmt.Errorf("%w: answer %d: card not found", domain.ErrNotFound, i+1)
		}
		loaded[i] = card
	}

	// Phase 2: apply schedules and record reviews.
	applied := make([]AppliedSchedule, 0, len(answers))
	reviews := make([]domain.Review, 0, len(answers))
	for i, a := range answers {
		card := loaded[i]
		sched, err := domain.ApplyAnswer(card.Box, card.Status, a.Result == domain.ResultCorrect, now)
		if err != nil {
			return nil, fmt.Errorf("%w: answer %d: %v", domain.ErrValidation, i+1, err)
		}
		if err := s.cards.UpdateSchedule(ctx, userID, card.ID, sched, now); err != nil {
			return nil, err
		}
		reviews = append(reviews, domain.Review{
			UserID:     userID,
			CardID:     card.ID,
			Result:     a.Result,
			Mode:       a.Mode,
			Direction:  a.Direction,
			ResponseMS: a.ResponseMS,
			CreatedAt:  now,
		})
		applied = append(applied, AppliedSchedule{
			CardID: card.ID, Box: sched.Box, Status: sched.Status, NextReviewAt: sched.NextReviewAt,
		})
	}
	if err := s.reviews.AddBatch(ctx, reviews); err != nil {
		return nil, err
	}
	return applied, nil
}

func validateQueueOptions(opts QueueOptions) error {
	switch opts.Scope {
	case ScopeDeck, ScopeAll, ScopeDue:
	default:
		return fmt.Errorf("%w: scope must be one of: deck, all, due", domain.ErrValidation)
	}
	if opts.Scope == ScopeDeck && opts.DeckID <= 0 {
		return fmt.Errorf("%w: deck id is required for scope=deck", domain.ErrValidation)
	}
	if opts.Limit < 0 {
		return fmt.Errorf("%w: limit must not be negative", domain.ErrValidation)
	}
	if opts.Mode != "" && !opts.Mode.Valid() {
		return fmt.Errorf("%w: unknown mode %q", domain.ErrValidation, opts.Mode)
	}
	if opts.Direction != "" && !opts.Direction.Valid() {
		return fmt.Errorf("%w: unknown direction %q", domain.ErrValidation, opts.Direction)
	}
	return nil
}
