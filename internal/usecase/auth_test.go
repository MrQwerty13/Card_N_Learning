package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

func newAuthService(t *testing.T, provider port.OAuthProvider) (*AuthService, *fakeUsers, *fakeSessions, *fakeClock) {
	t.Helper()
	users := newFakeUsers()
	sessions := newFakeSessions()
	clock := &fakeClock{t: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)}
	return NewAuthService(users, sessions, provider, clock), users, sessions, clock
}

func loginOrDie(t *testing.T, svc *AuthService, state string) (string, domain.User) {
	t.Helper()
	raw, user, err := svc.Login(context.Background(), "code", state, state, "http://127.0.0.1/api/auth/callback")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return raw, user
}

func TestAuthLoginCreatesFirstUser(t *testing.T) {
	svc, _, _, _ := newAuthService(t, &fakeOAuth{profile: port.OAuthProfile{
		ID: "y1", Login: "ivan", DisplayName: "Иван", Email: "i@ya.ru",
	}})
	raw, user := loginOrDie(t, svc, "st")
	if user.ID != 1 || user.Login != "ivan" {
		t.Fatalf("user = %+v, want id 1 / ivan", user)
	}
	got, err := svc.Authorize(context.Background(), raw)
	if err != nil || got.ID != 1 {
		t.Fatalf("Authorize = %+v, %v", got, err)
	}
	if _, err := svc.Authorize(context.Background(), "garbage"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("garbage token err = %v, want not found", err)
	}
}

func TestAuthLegacyUserIsClaimed(t *testing.T) {
	svc, users, _, _ := newAuthService(t, &fakeOAuth{profile: port.OAuthProfile{ID: "y1", Login: "owner"}})
	// Data that existed before authentication belongs to user 1.
	if err := users.EnsureLocalUser(context.Background(), 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, user := loginOrDie(t, svc, "st")
	if user.ID != 1 || user.YandexID != "y1" {
		t.Fatalf("user = %+v, want legacy id 1 bound to y1", user)
	}
}

func TestAuthSecondProfileGetsNewUser(t *testing.T) {
	provider := &fakeOAuth{profile: port.OAuthProfile{ID: "y1", Login: "first"}}
	svc, _, _, _ := newAuthService(t, provider)
	loginOrDie(t, svc, "st")

	provider.profile = port.OAuthProfile{ID: "y2", Login: "second"}
	_, user2 := loginOrDie(t, svc, "st")
	if user2.ID != 2 || user2.Login != "second" {
		t.Fatalf("second user = %+v, want id 2", user2)
	}

	// Re-login of the first profile keeps id 1 (no third user).
	provider.profile = port.OAuthProfile{ID: "y1", Login: "first-renamed"}
	_, user1 := loginOrDie(t, svc, "st")
	if user1.ID != 1 || user1.Login != "first-renamed" {
		t.Fatalf("relogin user = %+v, want id 1 with refreshed profile", user1)
	}
}

func TestAuthStateMismatch(t *testing.T) {
	svc, _, sessions, _ := newAuthService(t, &fakeOAuth{profile: port.OAuthProfile{ID: "y1"}})
	_, _, err := svc.Login(context.Background(), "code", "attacker", "expected", "http://x")
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("err = %v, want validation", err)
	}
	if len(sessions.sessions) != 0 {
		t.Errorf("session must not be created on state mismatch")
	}
}

func TestAuthLogoutAndExpiry(t *testing.T) {
	svc, _, _, clock := newAuthService(t, &fakeOAuth{profile: port.OAuthProfile{ID: "y1"}})
	raw, _ := loginOrDie(t, svc, "st")

	if err := svc.Logout(context.Background(), raw); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authorize(context.Background(), raw); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after logout err = %v", err)
	}
	if err := svc.Logout(context.Background(), raw); err != nil {
		t.Errorf("second logout must be idempotent: %v", err)
	}

	raw2, _ := loginOrDie(t, svc, "st")
	clock.advance(SessionTTL + time.Minute)
	if _, err := svc.Authorize(context.Background(), raw2); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expired session err = %v, want not found", err)
	}
}

func TestAuthNotConfigured(t *testing.T) {
	svc, _, _, _ := newAuthService(t, nil)
	if svc.Configured() {
		t.Error("Configured() = true with nil provider")
	}
	if _, _, err := svc.Login(context.Background(), "code", "s", "s", "http://x"); !errors.Is(err, domain.ErrUnavailable) {
		t.Errorf("Login err = %v, want unavailable", err)
	}
}
