package sqlite

import (
	"context"
	"database/sql"
	"time"
)

// UserRepo implements port.UserRepository.
type UserRepo struct {
	db *sql.DB
}

// NewUserRepo creates a UserRepo.
func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{db: db}
}

// EnsureLocalUser inserts the local user row if it does not exist yet.
func (r *UserRepo) EnsureLocalUser(ctx context.Context, id int64, now time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO users (id, created_at) VALUES (?, ?)`,
		id, formatTime(now))
	return mapErr(err)
}
