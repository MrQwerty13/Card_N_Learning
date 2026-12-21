package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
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

const userCols = `id, yandex_id, login, display_name, email, created_at, last_login_at`

func scanUser(row interface{ Scan(dest ...any) error }) (domain.User, error) {
	var (
		u         domain.User
		yandexID  sql.NullString
		lastLogin sql.NullString
		createdAt string
	)
	err := row.Scan(&u.ID, &yandexID, &u.Login, &u.DisplayName, &u.Email,
		&createdAt, &lastLogin)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	u.YandexID = yandexID.String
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

// GetByYandexID returns the user bound to the Yandex subject id.
func (r *UserRepo) GetByYandexID(ctx context.Context, yandexID string) (domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE yandex_id = ?`, yandexID)
	return scanUser(row)
}

// GetByID returns the user by primary key.
func (r *UserRepo) GetByID(ctx context.Context, id int64) (domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE id = ?`, id)
	return scanUser(row)
}

// UpsertOAuth implements the login binding rules (see port.UserRepository).
func (r *UserRepo) UpsertOAuth(ctx context.Context, p port.OAuthProfile, now time.Time) (domain.User, error) {
	// 1. Already bound → refresh the stored profile.
	if u, err := r.GetByYandexID(ctx, p.ID); err == nil {
		_, updErr := r.db.ExecContext(ctx,
			`UPDATE users SET login = ?, display_name = ?, email = ?, last_login_at = ? WHERE id = ?`,
			p.Login, p.DisplayName, p.Email, formatTime(now), u.ID)
		if updErr != nil {
			return domain.User{}, mapErr(updErr)
		}
		return r.GetByID(ctx, u.ID)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, err
	}

	// 2. First login on this instance claims the legacy local user (id 1):
	//    all pre-authentication data belongs to whoever signs in first.
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET yandex_id = ?, login = ?, display_name = ?, email = ?, last_login_at = ?
		 WHERE id = 1 AND yandex_id IS NULL`,
		p.ID, p.Login, p.DisplayName, p.Email, formatTime(now))
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return r.GetByID(ctx, 1)
	}

	// 3. A new account.
	res, err = r.db.ExecContext(ctx,
		`INSERT INTO users (yandex_id, login, display_name, email, created_at, last_login_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.ID, p.Login, p.DisplayName, p.Email, formatTime(now), formatTime(now))
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.User{}, err
	}
	return r.GetByID(ctx, id)
}
