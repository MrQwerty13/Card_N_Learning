package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// DeckRepo implements port.DeckRepository.
type DeckRepo struct {
	db *sql.DB
}

// NewDeckRepo creates a DeckRepo.
func NewDeckRepo(db *sql.DB) *DeckRepo {
	return &DeckRepo{db: db}
}

// Create inserts a new deck and stores the generated id in deck.ID.
func (r *DeckRepo) Create(ctx context.Context, deck *domain.Deck) error {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO decks (user_id, title, language, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`,
		deck.UserID, deck.Title, string(deck.Language),
		formatTime(deck.CreatedAt), formatTime(deck.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("sqlite: deck last id: %w", err)
	}
	deck.ID = id
	return nil
}

// Get returns one deck of the user.
func (r *DeckRepo) Get(ctx context.Context, userID, deckID int64) (domain.Deck, error) {
	var d domain.Deck
	var lang, created, updated string
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, title, language, created_at, updated_at
		FROM decks WHERE id = ? AND user_id = ?`, deckID, userID).
		Scan(&d.ID, &d.UserID, &d.Title, &lang, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Deck{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Deck{}, mapErr(err)
	}
	d.Language = domain.Language(lang)
	if d.CreatedAt, err = parseTime(created); err != nil {
		return domain.Deck{}, err
	}
	if d.UpdatedAt, err = parseTime(updated); err != nil {
		return domain.Deck{}, err
	}
	return d, nil
}

// List returns all decks of the user with card and due counters.
func (r *DeckRepo) List(ctx context.Context, userID int64, now time.Time) ([]domain.DeckWithCounts, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT d.id, d.user_id, d.title, d.language, d.created_at, d.updated_at,
		       (SELECT COUNT(*) FROM cards c WHERE c.deck_id = d.id),
		       (SELECT COUNT(*) FROM cards c WHERE c.deck_id = d.id AND c.next_review_at <= ?)
		FROM decks d
		WHERE d.user_id = ?
		ORDER BY d.title COLLATE NOCASE`, formatTime(now), userID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	var out []domain.DeckWithCounts
	for rows.Next() {
		var d domain.DeckWithCounts
		var lang, created, updated string
		if err := rows.Scan(&d.ID, &d.UserID, &d.Title, &lang, &created, &updated,
			&d.CardCount, &d.DueCount); err != nil {
			return nil, mapErr(err)
		}
		d.Language = domain.Language(lang)
		if d.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		if d.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, mapErr(rows.Err())
}

// Update applies a patch to a deck. Returns domain.ErrNotFound if the deck
// does not belong to the user.
func (r *DeckRepo) Update(ctx context.Context, userID, deckID int64, upd domain.DeckUpdate, updatedAt time.Time) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE decks SET title = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		*upd.Title, formatTime(updatedAt), deckID, userID)
	if err != nil {
		return mapErr(err)
	}
	return affectedOne(res)
}

// Delete removes a deck owned by the user.
func (r *DeckRepo) Delete(ctx context.Context, userID, deckID int64) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM decks WHERE id = ? AND user_id = ?`, deckID, userID)
	if err != nil {
		return mapErr(err)
	}
	return affectedOne(res)
}

func affectedOne(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: rows affected: %w", err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
