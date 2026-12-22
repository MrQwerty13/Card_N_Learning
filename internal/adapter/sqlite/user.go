package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// UserRepo implements port.UserRepository.
type UserRepo struct {
	db *sql.DB
}

// NewUserRepo creates a UserRepo.
func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{db: db}
}

const userCols = `id, login, created_at, last_login_at, password_hash`

func scanUser(row interface{ Scan(dest ...any) error }) (domain.User, error) {
	var (
		u         domain.User
		lastLogin sql.NullString
		createdAt string
	)
	err := row.Scan(&u.ID, &u.Login, &createdAt, &lastLogin, &u.PasswordHash)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	if u.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.User{}, err
	}
	if lastLogin.Valid && lastLogin.String != "" {
		if u.LastLoginAt, err = parseTime(lastLogin.String); err != nil {
			return domain.User{}, err
		}
	}
	return u, nil
}

// GetByID returns the user by primary key.
func (r *UserRepo) GetByID(ctx context.Context, id int64) (domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE id = ?`, id)
	return scanUser(row)
}

// GetByLogin returns the user with that login.
func (r *UserRepo) GetByLogin(ctx context.Context, login string) (domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE login = ?`, login)
	return scanUser(row)
}

// Count returns the number of registered accounts (password set); a
// passwordless legacy row does not count, so it cannot block the first
// registration.
func (r *UserRepo) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE password_hash <> ''`).Scan(&n)
	return n, mapErr(err)
}

// CreateUser implements the registration rules (see port.UserRepository):
// the first account claims the legacy local user (id 1, passwordless row
// left over from before login existed), later accounts get fresh ids and
// duplicate logins map to domain.ErrDuplicate.
func (r *UserRepo) CreateUser(ctx context.Context, login, passwordHash string, now time.Time) (domain.User, error) {
	// 1. Claim the legacy row while it is still passwordless.
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET login = ?, password_hash = ?, last_login_at = ?
		 WHERE id = 1 AND password_hash = ''`,
		login, passwordHash, formatTime(now))
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return r.GetByID(ctx, 1)
	}

	// 2. A new account (unique login is enforced by idx_users_login).
	res, err = r.db.ExecContext(ctx,
		`INSERT INTO users (login, password_hash, created_at, last_login_at)
		 VALUES (?, ?, ?, ?)`,
		login, passwordHash, formatTime(now), formatTime(now))
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.User{}, err
	}
	return r.GetByID(ctx, id)
}

// TouchLogin stamps the last-login time after a successful password login.
func (r *UserRepo) TouchLogin(ctx context.Context, id int64, now time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET last_login_at = ? WHERE id = ?`, formatTime(now), id)
	return mapErr(err)
}
