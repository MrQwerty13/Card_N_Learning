package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// ReviewRepo implements port.ReviewRepository.
type ReviewRepo struct {
	db *sql.DB
}

// NewReviewRepo creates a ReviewRepo.
func NewReviewRepo(db *sql.DB) *ReviewRepo {
	return &ReviewRepo{db: db}
}

// Add inserts one review and stores the generated id in review.ID.
func (r *ReviewRepo) Add(ctx context.Context, review *domain.Review) error {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO reviews (user_id, card_id, result, mode, direction, response_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		review.UserID, review.CardID, string(review.Result), string(review.Mode),
		string(review.Direction), review.ResponseMS, formatTime(review.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	review.ID = id
	return nil
}

// AddBatch inserts many reviews in one transaction.
func (r *ReviewRepo) AddBatch(ctx context.Context, reviews []domain.Review) error {
	if len(reviews) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	for i := range reviews {
		rv := &reviews[i]
		_, err := tx.ExecContext(ctx, `
			INSERT INTO reviews (user_id, card_id, result, mode, direction, response_ms, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			rv.UserID, rv.CardID, string(rv.Result), string(rv.Mode),
			string(rv.Direction), rv.ResponseMS, formatTime(rv.CreatedAt))
		if err != nil {
			tx.Rollback()
			return mapErr(err)
		}
	}
	return tx.Commit()
}

// Totals returns the lifetime review count and correct-answer count.
func (r *ReviewRepo) Totals(ctx context.Context, userID int64) (total, correct int, err error) {
	err = r.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN result = 'correct' THEN 1 ELSE 0 END), 0)
		FROM reviews WHERE user_id = ?`, userID).
		Scan(&total, &correct)
	if err != nil {
		return 0, 0, mapErr(err)
	}
	return total, correct, nil
}

// Since returns reviews created at or after the given instant (chronological).
func (r *ReviewRepo) Since(ctx context.Context, userID int64, since time.Time) ([]domain.Review, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, card_id, result, mode, direction, response_ms, created_at
		FROM reviews
		WHERE user_id = ? AND created_at >= ?
		ORDER BY created_at ASC, id ASC`,
		userID, formatTime(since))
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	var out []domain.Review
	for rows.Next() {
		var (
			rv        domain.Review
			result    string
			mode      string
			direction string
			created   string
		)
		if err := rows.Scan(&rv.ID, &rv.UserID, &rv.CardID, &result, &mode,
			&direction, &rv.ResponseMS, &created); err != nil {
			return nil, err
		}
		rv.Result = domain.ReviewResult(result)
		rv.Mode = domain.StudyMode(mode)
		rv.Direction = domain.Direction(direction)
		if rv.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, rv)
	}
	return out, rows.Err()
}
