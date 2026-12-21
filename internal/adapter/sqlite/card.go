package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// CardRepo implements port.CardRepository.
type CardRepo struct {
	db *sql.DB
}

// NewCardRepo creates a CardRepo.
func NewCardRepo(db *sql.DB) *CardRepo {
	return &CardRepo{db: db}
}

const cardColumns = `id, user_id, deck_id, word, word_norm, translation,
	example, note, status, box, next_review_at, created_at, updated_at`

func scanCard(scan func(dest ...any) error) (domain.Card, error) {
	var c domain.Card
	var wordNorm, status, created, updated, next string
	err := scan(&c.ID, &c.UserID, &c.DeckID, &c.Word, &wordNorm, &c.Translation,
		&c.Example, &c.Note, &status, &c.Box, &next, &created, &updated)
	if err != nil {
		return domain.Card{}, err
	}
	c.Status = domain.CardStatus(status)
	if c.NextReviewAt, err = parseTime(next); err != nil {
		return domain.Card{}, err
	}
	if c.CreatedAt, err = parseTime(created); err != nil {
		return domain.Card{}, err
	}
	if c.UpdatedAt, err = parseTime(updated); err != nil {
		return domain.Card{}, err
	}
	return c, nil
}

// Create inserts a card; a duplicate word in the same deck maps to
// domain.ErrDuplicate.
func (r *CardRepo) Create(ctx context.Context, card *domain.Card) error {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO cards (user_id, deck_id, word, word_norm, translation,
			example, note, status, box, next_review_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		card.UserID, card.DeckID, card.Word, domain.NormalizeWord(card.Word),
		card.Translation, card.Example, card.Note, string(card.Status), card.Box,
		formatTime(card.NextReviewAt), formatTime(card.CreatedAt), formatTime(card.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("sqlite: card last id: %w", err)
	}
	card.ID = id
	return nil
}

// CreateBatch inserts all cards in a single transaction; on any error
// (including duplicates) nothing is saved.
func (r *CardRepo) CreateBatch(ctx context.Context, cards []domain.Card) error {
	if len(cards) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	for i := range cards {
		c := &cards[i]
		res, err := tx.ExecContext(ctx, `
			INSERT INTO cards (user_id, deck_id, word, word_norm, translation,
				example, note, status, box, next_review_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.UserID, c.DeckID, c.Word, domain.NormalizeWord(c.Word),
			c.Translation, c.Example, c.Note, string(c.Status), c.Box,
			formatTime(c.NextReviewAt), formatTime(c.CreatedAt), formatTime(c.UpdatedAt))
		if err != nil {
			tx.Rollback()
			return mapErr(err)
		}
		if c.ID, err = res.LastInsertId(); err != nil {
			tx.Rollback()
			return fmt.Errorf("sqlite: card last id: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return mapErr(err)
	}
	return nil
}

// Get returns one card of the user.
func (r *CardRepo) Get(ctx context.Context, userID, cardID int64) (domain.Card, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+cardColumns+` FROM cards WHERE id = ? AND user_id = ?`, cardID, userID)
	c, err := scanCard(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Card{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Card{}, mapErr(err)
	}
	return c, nil
}

// escapeLike escapes LIKE wildcards in user input.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// ListByDeck returns cards of a deck, optionally filtered by a substring
// of the word (normalized) or the translation.
func (r *CardRepo) ListByDeck(ctx context.Context, userID, deckID int64, query string) ([]domain.Card, error) {
	args := []any{deckID, userID}
	where := `deck_id = ? AND user_id = ?`
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + escapeLike(strings.ToLower(q)) + "%"
		where += ` AND (word_norm LIKE ? ESCAPE '\' OR LOWER(translation) LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+cardColumns+` FROM cards WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	return collectCards(rows)
}

// ListAll returns every card of the user ordered by id.
func (r *CardRepo) ListAll(ctx context.Context, userID int64) ([]domain.Card, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+cardColumns+` FROM cards WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	return collectCards(rows)
}

// Due returns cards due for review (next_review_at <= now), most overdue
// first. Empty deckIDs means all decks; limit <= 0 means no limit.
func (r *CardRepo) Due(ctx context.Context, userID int64, deckIDs []int64, now time.Time, limit int) ([]domain.Card, error) {
	where := `user_id = ? AND next_review_at <= ?`
	args := []any{userID, formatTime(now)}
	if len(deckIDs) > 0 {
		placeholders := make([]string, len(deckIDs))
		for i, id := range deckIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		where += ` AND deck_id IN (` + strings.Join(placeholders, ",") + `)`
	}
	q := `SELECT ` + cardColumns + ` FROM cards WHERE ` + where + ` ORDER BY next_review_at ASC, id ASC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	return collectCards(rows)
}

// CountWord counts occurrences of the normalized word in the deck.
func (r *CardRepo) CountWord(ctx context.Context, userID, deckID int64, normalizedWord string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM cards WHERE user_id = ? AND deck_id = ? AND word_norm = ?`,
		userID, deckID, normalizedWord).Scan(&n)
	return n, mapErr(err)
}

// Update applies a content patch to a card (including a possible move to
// another deck). Returns domain.ErrNotFound if the card is not the user's.
func (r *CardRepo) Update(ctx context.Context, userID, cardID int64, upd domain.CardUpdate, updatedAt time.Time) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(updatedAt)}
	if upd.DeckID != nil {
		sets = append(sets, "deck_id = ?")
		args = append(args, *upd.DeckID)
	}
	if upd.Word != nil {
		sets = append(sets, "word = ?", "word_norm = ?")
		args = append(args, *upd.Word, domain.NormalizeWord(*upd.Word))
	}
	if upd.Translation != nil {
		sets = append(sets, "translation = ?")
		args = append(args, *upd.Translation)
	}
	if upd.Example != nil {
		sets = append(sets, "example = ?")
		args = append(args, *upd.Example)
	}
	if upd.Note != nil {
		sets = append(sets, "note = ?")
		args = append(args, *upd.Note)
	}
	args = append(args, cardID, userID)
	res, err := r.db.ExecContext(ctx,
		`UPDATE cards SET `+strings.Join(sets, ", ")+` WHERE id = ? AND user_id = ?`, args...)
	if err != nil {
		return mapErr(err)
	}
	return affectedOne(res)
}

// UpdateSchedule stores the new Leitner schedule after an answer.
func (r *CardRepo) UpdateSchedule(ctx context.Context, userID, cardID int64, s domain.Schedule, updatedAt time.Time) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE cards SET box = ?, status = ?, next_review_at = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		s.Box, string(s.Status), formatTime(s.NextReviewAt),
		formatTime(updatedAt), cardID, userID)
	if err != nil {
		return mapErr(err)
	}
	return affectedOne(res)
}

// Delete removes a card of the user.
func (r *CardRepo) Delete(ctx context.Context, userID, cardID int64) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM cards WHERE id = ? AND user_id = ?`, cardID, userID)
	if err != nil {
		return mapErr(err)
	}
	return affectedOne(res)
}

// DeleteByDeck removes all cards of a deck.
func (r *CardRepo) DeleteByDeck(ctx context.Context, userID, deckID int64) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM cards WHERE user_id = ? AND deck_id = ?`, userID, deckID)
	return mapErr(err)
}

func collectCards(rows *sql.Rows) ([]domain.Card, error) {
	var out []domain.Card
	for rows.Next() {
		c, err := scanCard(rows.Scan)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}
