package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// SessionRepo implements port.SessionRepository.
type SessionRepo struct {
	db *sql.DB
}

// NewSessionRepo creates a SessionRepo.
func NewSessionRepo(db *sql.DB) *SessionRepo {
	return &SessionRepo{db: db}
}

// Create stores a new session.
func (r *SessionRepo) Create(ctx context.Context, s domain.Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		s.TokenHash, s.UserID, formatTime(s.CreatedAt), formatTime(s.ExpiresAt))
	return mapErr(err)
}

// Get returns the session for the token hash.
func (r *SessionRepo) Get(ctx context.Context, tokenHash string) (domain.Session, error) {
	var (
		s         domain.Session
		createdAt string
		expiresAt string
	)
	err := r.db.QueryRowContext(ctx,
		`SELECT token_hash, user_id, created_at, expires_at FROM sessions WHERE token_hash = ?`,
		tokenHash).Scan(&s.TokenHash, &s.UserID, &createdAt, &expiresAt)
	if err != nil {
		return domain.Session{}, mapErr(err)
	}
	if s.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.Session{}, err
	}
	if s.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return domain.Session{}, err
	}
	return s, nil
}

// Delete removes a session (logout).
func (r *SessionRepo) Delete(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return mapErr(err)
}

// DeleteExpired removes sessions that are no longer valid.
func (r *SessionRepo) DeleteExpired(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at <= ?`, formatTime(now))
	return mapErr(err)
}
