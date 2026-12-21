package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/auth"
	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// Session lifetime of the login cookie.
const SessionTTL = 30 * 24 * time.Hour

// AuthService drives the Yandex-only login flow and session lookup.
type AuthService struct {
	users    port.UserRepository
	sessions port.SessionRepository
	oauth    port.OAuthProvider
	clock    port.Clock
}

// NewAuthService creates an AuthService. A nil provider means OAuth is
// not configured; the HTTP layer reports that instead of redirecting.
func NewAuthService(users port.UserRepository, sessions port.SessionRepository,
	oauth port.OAuthProvider, clock port.Clock) *AuthService {
	return &AuthService{users: users, sessions: sessions, oauth: oauth, clock: clock}
}

// Configured reports whether provider credentials are available.
func (s *AuthService) Configured() bool {
	return s != nil && s.oauth != nil
}

// AuthURL returns the provider consent URL for the given state.
func (s *AuthService) AuthURL(state, redirectURI string) string {
	return s.oauth.AuthURL(state, redirectURI)
}

// Login completes the OAuth callback: validates the state, exchanges the
// code, binds the profile to a user and opens a session. It returns the
// raw session token for the cookie and the authenticated user.
func (s *AuthService) Login(ctx context.Context, code, state, expectedState, redirectURI string) (string, domain.User, error) {
	if s == nil || s.oauth == nil {
		return "", domain.User{}, fmt.Errorf("%w: yandex oauth is not configured", domain.ErrUnavailable)
	}
	if code == "" {
		return "", domain.User{}, fmt.Errorf("%w: missing authorization code", domain.ErrValidation)
	}
	if state == "" || expectedState == "" || state != expectedState {
		return "", domain.User{}, fmt.Errorf("%w: oauth state mismatch", domain.ErrValidation)
	}

	token, err := s.oauth.Exchange(ctx, code, redirectURI)
	if err != nil {
		return "", domain.User{}, err
	}
	profile, err := s.oauth.Profile(ctx, token)
	if err != nil {
		return "", domain.User{}, err
	}
	user, err := s.users.UpsertOAuth(ctx, profile, s.clock.Now())
	if err != nil {
		return "", domain.User{}, err
	}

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
