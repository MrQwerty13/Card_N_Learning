package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"fmt"

	"github.com/MrQwerty13/Card_N_Learning/internal/auth"
	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// Session lifetime of the login cookie.
const SessionTTL = 30 * 24 * time.Hour

// minPasswordLen is the only password policy for now.
const minPasswordLen = 6

// AuthService drives login/password authentication and sessions.
type AuthService struct {
	users         port.UserRepository
	sessions      port.SessionRepository
	clock         port.Clock
	allowRegister bool
}

// NewAuthService creates an AuthService. allowRegister re-opens
// registration after the first account exists (env ALLOW_REGISTER).
func NewAuthService(users port.UserRepository, sessions port.SessionRepository,
	clock port.Clock, allowRegister bool) *AuthService {
	return &AuthService{users: users, sessions: sessions, clock: clock,
		allowRegister: allowRegister}
}

// CanRegister reports whether new accounts may be created: always for the
// first account on a fresh instance, afterwards only when registration
// was explicitly re-opened.
func (s *AuthService) CanRegister(ctx context.Context) bool {
	if s == nil {
		return false
	}
	if s.allowRegister {
		return true
	}
	n, err := s.users.Count(ctx)
	return err == nil && n == 0
}

// Register creates an account and opens a session. The first account on
// the instance claims the legacy local user (id 1) with all its data.
func (s *AuthService) Register(ctx context.Context, login, password string) (string, domain.User, error) {
	if s == nil {
		return "", domain.User{}, errAuthUnavailable()
	}
	login = NormalizeLogin(login)
	if err := validateCredentials(login, password); err != nil {
		return "", domain.User{}, err
	}
	if !s.CanRegister(ctx) {
		return "", domain.User{}, domain.ErrForbidden
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", domain.User{}, err
	}
	user, err := s.users.CreateUser(ctx, login, hash, s.clock.Now())
	if err != nil {
		if errors.Is(err, domain.ErrDuplicate) {
			err = fmt.Errorf("%w: логин уже занят", domain.ErrDuplicate)
		}
		return "", domain.User{}, err
	}
	return s.openSession(ctx, user)
}

// Login verifies the password and opens a session. Wrong credentials are
// reported as ErrUnauthorized without revealing whether the login exists.
func (s *AuthService) Login(ctx context.Context, login, password string) (string, domain.User, error) {
	if s == nil {
		return "", domain.User{}, errAuthUnavailable()
	}
	login = NormalizeLogin(login)
	if login == "" || password == "" {
		return "", domain.User{}, domain.ErrUnauthorized
	}
	user, err := s.users.GetByLogin(ctx, login)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.User{}, domain.ErrUnauthorized
		}
		return "", domain.User{}, err
	}
	if !auth.VerifyPassword(user.PasswordHash, password) {
		return "", domain.User{}, domain.ErrUnauthorized
	}
	now := s.clock.Now()
	_ = s.users.TouchLogin(ctx, user.ID, now)
	user.LastLoginAt = now
	return s.openSession(ctx, user)
}

// Authorize resolves a raw cookie token to its user; an unknown or
// expired session yields domain.ErrNotFound.
func (s *AuthService) Authorize(ctx context.Context, rawToken string) (domain.User, error) {
	if s == nil || rawToken == "" {
		return domain.User{}, domain.ErrNotFound
	}
	sess, err := s.sessions.Get(ctx, auth.HashToken(rawToken))
	if err != nil {
		return domain.User{}, err
	}
	if !s.clock.Now().Before(sess.ExpiresAt) {
		_ = s.sessions.Delete(ctx, sess.TokenHash)
		return domain.User{}, domain.ErrNotFound
	}
	return s.users.GetByID(ctx, sess.UserID)
}

// Logout removes the session for the raw cookie token.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if s == nil || rawToken == "" {
		return nil
	}
	err := s.sessions.Delete(ctx, auth.HashToken(rawToken))
	if errors.Is(err, domain.ErrNotFound) {
		return nil // already gone — logout is idempotent
	}
	return err
}

// openSession issues a fresh session token for the user.
func (s *AuthService) openSession(ctx context.Context, user domain.User) (string, domain.User, error) {
	raw, hash := auth.NewToken()
	now := s.clock.Now()
	if err := s.sessions.DeleteExpired(ctx, now); err != nil {
		return "", domain.User{}, err
	}
	if err := s.sessions.Create(ctx, domain.Session{
		TokenHash: hash,
		UserID:    user.ID,
		CreatedAt: now,
		ExpiresAt: now.Add(SessionTTL),
	}); err != nil {
		return "", domain.User{}, err
	}
	return raw, user, nil
}

// NormalizeLogin lowercases and trims a login before storage/lookup.
func NormalizeLogin(login string) string {
	return strings.ToLower(strings.TrimSpace(login))
}

// validateCredentials returns domain.ErrValidation-wrapped messages so the
// HTTP layer maps them to 400 with the text shown to the user.
func validateCredentials(login, password string) error {
	if len(login) < 3 || len(login) > 32 {
		return fmt.Errorf("%w: логин: от 3 до 32 символов", domain.ErrValidation)
	}
	for _, r := range login {
		ok := r == '_' || r == '-' ||
			(r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if !ok {
			return fmt.Errorf("%w: логин: только латиница, цифры, _ и -", domain.ErrValidation)
		}
	}
	if len(password) < minPasswordLen {
		return fmt.Errorf("%w: пароль: минимум 6 символов", domain.ErrValidation)
	}
	return nil
}

func errAuthUnavailable() error { return errors.New("auth unavailable") }
