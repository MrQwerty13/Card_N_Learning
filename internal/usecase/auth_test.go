package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func newAuthService(t *testing.T, allowRegister bool) (*AuthService, *fakeUsers, *fakeSessions, *fakeClock) {
	t.Helper()
	users := newFakeUsers()
	sessions := newFakeSessions()
	clock := &fakeClock{t: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)}
	return NewAuthService(users, sessions, clock, allowRegister), users, sessions, clock
}

func registerOrDie(t *testing.T, svc *AuthService, login string) (string, domain.User) {
	t.Helper()
	raw, user, err := svc.Register(context.Background(), login, "secret1")
	if err != nil {
		t.Fatalf("Register(%q): %v", login, err)
	}
	return raw, user
}

func TestRegisterFirstUserClaimsAndOpensSession(t *testing.T) {
	svc, _, _, _ := newAuthService(t, false)
	raw, user := registerOrDie(t, svc, "ivan")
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

func TestRegisterClaimsLegacyUser(t *testing.T) {
	svc, users, _, _ := newAuthService(t, false)
	// Data that existed before login was introduced belongs to user 1.
	users.seedLegacy(1, time.Now())
	_, user := registerOrDie(t, svc, "owner")
	if user.ID != 1 || user.Login != "owner" {
		t.Fatalf("user = %+v, want legacy id 1 claimed by owner", user)
	}
}

func TestSecondRegisterGetsNewUser(t *testing.T) {
	svc, _, _, _ := newAuthService(t, true)
	_, first := registerOrDie(t, svc, "first")
	_, second := registerOrDie(t, svc, "second")
	if first.ID != 1 || second.ID != 2 {
		t.Fatalf("ids = %d, %d; want 1, 2", first.ID, second.ID)
	}
}

func TestDuplicateLoginRejected(t *testing.T) {
	svc, _, sessions, _ := newAuthService(t, true)
	registerOrDie(t, svc, "ivan")
	if _, _, err := svc.Register(context.Background(), "ivan", "secret1"); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("err = %v, want duplicate", err)
	}
	if len(sessions.sessions) != 1 {
		t.Errorf("duplicate register must not open a session")
	}
}

func TestRegisterValidation(t *testing.T) {
	svc, _, _, _ := newAuthService(t, true)
	cases := []struct{ login, pass string }{
		{"ab", "secret1"}, // login too short
		{"aaaaaaaaaabbbbbbbbbbccccccccccddddddddde", "secret1"}, // 41 chars

		{"иван", "secret1"}, // non-latin login
		{"ivan", "short"},   // password too short
	}
	for _, c := range cases {
		if _, _, err := svc.Register(context.Background(), c.login, c.pass); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Register(%q, %q) err = %v, want validation", c.login, c.pass, err)
		}
	}
}

func TestRegisterClosedAfterFirstAccount(t *testing.T) {
	svc, _, _, _ := newAuthService(t, false)
	registerOrDie(t, svc, "owner")
	if svc.CanRegister(context.Background()) {
		t.Error("CanRegister = true after first account with allowRegister=false")
	}
	if _, _, err := svc.Register(context.Background(), "intruder", "secret1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}

	open := NewAuthService(newFakeUsers(), newFakeSessions(),
		&fakeClock{t: time.Now()}, true)
	registerOrDie(t, open, "owner")
	if !open.CanRegister(context.Background()) {
		t.Error("CanRegister = false with allowRegister=true")
	}
	if _, user := registerOrDie(t, open, "friend"); user.ID != 2 {
		t.Errorf("friend id = %d, want 2", user.ID)
	}
}

func TestLoginPassword(t *testing.T) {
	svc, _, _, _ := newAuthService(t, true)
	registerOrDie(t, svc, "ivan")

	raw, user, err := svc.Login(context.Background(), "ivan", "secret1")
	if err != nil || user.ID != 1 {
		t.Fatalf("Login = %+v, %v", user, err)
	}
	if got, err := svc.Authorize(context.Background(), raw); err != nil || got.Login != "ivan" {
		t.Errorf("Authorize = %+v, %v", got, err)
	}

	if _, _, err := svc.Login(context.Background(), "ivan", "wrong-pass"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("wrong password err = %v, want unauthorized", err)
	}
	if _, _, err := svc.Login(context.Background(), "nobody", "secret1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("unknown login err = %v, want unauthorized", err)
	}
	if _, _, err := svc.Login(context.Background(), "", ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("empty credentials err = %v, want unauthorized", err)
	}
}

func TestLoginNormalizesCase(t *testing.T) {
	svc, _, _, _ := newAuthService(t, false)
	registerOrDie(t, svc, "Ivan")
	if _, user, err := svc.Login(context.Background(), "  IVAN ", "secret1"); err != nil || user.ID != 1 {
		t.Fatalf("Login with messy case = %+v, %v", user, err)
	}
}

func TestLogoutAndExpiry(t *testing.T) {
	svc, _, _, clock := newAuthService(t, true)
	raw, _ := registerOrDie(t, svc, "ivan")

	if err := svc.Logout(context.Background(), raw); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authorize(context.Background(), raw); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after logout err = %v", err)
	}
	if err := svc.Logout(context.Background(), raw); err != nil {
		t.Errorf("second logout must be idempotent: %v", err)
	}

	raw2, _ := registerOrDie(t, svc, "ivan2")
	clock.advance(SessionTTL + time.Minute)
	if _, err := svc.Authorize(context.Background(), raw2); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expired session err = %v, want not found", err)
	}
}
