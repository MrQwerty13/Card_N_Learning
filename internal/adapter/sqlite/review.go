package sqlite

import (
	"context"
	"database/sql"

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
