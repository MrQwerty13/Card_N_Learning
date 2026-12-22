package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/translate"
)

func TestAuthRequired(t *testing.T) {
	env := newTestRouter(t)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/decks"},
		{http.MethodPost, "/api/decks"},
		{http.MethodGet, "/api/stats"},
		{http.MethodGet, "/api/export"},
		{http.MethodPost, "/api/import?mode=merge"},
		{http.MethodGet, "/api/study/queue?scope=all"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := env.serveRaw(req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", tc.method, tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"unauthorized"`) {
			t.Errorf("%s %s body = %q", tc.method, tc.path, rec.Body)
		}
	}

	// health and static stay public
	if rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/health", nil)); rec.Code != http.StatusOK {
		t.Errorf("health = %d", rec.Code)
	}
	if rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/", nil)); rec.Code != http.StatusOK {
		t.Errorf("static = %d", rec.Code)
	}
}

func TestAuthRegisterLoginLogout(t *testing.T) {
	env := newTestRouter(t)

	// anonymous
	rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"logged_in":false`) {
		t.Errorf("anonymous me = %s", rec.Body)
	}

	// default session (registered in newTestRouter)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec = env.serve(req, env.cookieValue)
	body := rec.Body.String()
	if !strings.Contains(body, `"logged_in":true`) || !strings.Contains(body, `"login":"tester"`) {
		t.Errorf("logged me = %s", body)
	}

	// wrong password and unknown login are both 401
	for _, tc := range []struct{ login, pass string }{
		{"tester", "wrong-pass"},
		{"nobody", "secret1"},
	} {
		rec := env.doWith("", http.MethodPost, "/api/auth/login", tc)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("login %s = %d %s, want 401", tc.login, rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), `"unauthorized"`) {
			t.Errorf("login %s body = %s", tc.login, rec.Body)
		}
	}

	// correct login issues a fresh session
	rec = env.doWith("", http.MethodPost, "/api/auth/login",
		map[string]string{"login": "TESTER", "password": "secret1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	var fresh string
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			fresh = c.Value
		}
	}
	if fresh == "" || fresh == env.cookieValue {
		t.Fatalf("login cookie = %q, want a new token", fresh)
	}

	// duplicate registration is 409
	rec = env.doWith("", http.MethodPost, "/api/auth/register",
		map[string]string{"login": "tester", "password": "secret1"})
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate register = %d %s, want 409", rec.Code, rec.Body)
	}

	// validation failures are 400
	rec = env.doWith("", http.MethodPost, "/api/auth/register",
		map[string]string{"login": "x", "password": "secret1"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("short login = %d %s, want 400", rec.Code, rec.Body)
	}

	// logout → session gone
	rec = env.do(http.MethodPost, "/api/auth/logout", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := env.doWith(env.cookieValue, http.MethodGet, "/api/decks", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("after logout decks = %d, want 401", rec.Code)
	}
	if rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)); !strings.Contains(rec.Body.String(), `"logged_in":false`) {
		t.Errorf("me after logout = %s", rec.Body)
	}
	// logout is idempotent
	if rec := env.do(http.MethodPost, "/api/auth/logout", nil); rec.Code != http.StatusOK {
		t.Errorf("second logout = %d", rec.Code)
	}
}

func TestRegistrationClosedAfterFirstAccount(t *testing.T) {
	env := newTestRouterCfg(t, translate.ProviderFake, false)

	// newTestRouterCfg already registered the first account ("tester").
	if rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)); !strings.Contains(rec.Body.String(), `"can_register":false`) {
		t.Errorf("me = %s, want can_register false", rec.Body)
	}
	rec := env.doWith("", http.MethodPost, "/api/auth/register",
		map[string]string{"login": "intruder", "password": "secret1"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("register closed = %d %s, want 403", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"forbidden"`) {
		t.Errorf("body = %s", rec.Body)
	}
	// login still works while registration is closed
	rec = env.doWith("", http.MethodPost, "/api/auth/login",
		map[string]string{"login": "tester", "password": "secret1"})
	if rec.Code != http.StatusOK {
		t.Errorf("login while closed = %d %s", rec.Code, rec.Body)
	}
}

func TestAuthMeWithoutService(t *testing.T) {
	mux := New(Deps{})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"logged_in":false`) {
		t.Errorf("me without auth service = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"can_register":false`) {
		t.Errorf("me without auth service = %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"login":"x","password":"secret1"}`)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("login without auth service = %d, want 503", rec.Code)
	}
}

func TestUserIsolation(t *testing.T) {
	env := newTestRouter(t)

	// user A (default, id 1) creates data
	if rec := env.do(http.MethodPost, "/api/decks", createDeckReq{Title: "A deck", Language: "en"}); rec.Code != http.StatusCreated {
		t.Fatalf("create deck: %s", rec.Body)
	}
	env.do(http.MethodPost, "/api/decks/1/cards", createCardReq{Word: "cat", Translation: "кот"})

	// user B registers from the same browser instance
	cookieB := env.loginAs("other")
	if cookieB == env.cookieValue {
		t.Fatal("second login must issue a different session")
	}

	rec := env.doWith(cookieB, http.MethodGet, "/api/decks", nil)
	if !strings.Contains(rec.Body.String(), `"decks":[]`) {
		t.Errorf("B sees A's decks: %s", rec.Body)
	}
	rec = env.doWith(cookieB, http.MethodGet, "/api/stats", nil)
	if !strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("B sees A's cards: %s", rec.Body)
	}
	// A still sees everything
	rec = env.do(http.MethodGet, "/api/decks", nil)
	if !strings.Contains(rec.Body.String(), "A deck") {
		t.Errorf("A lost its decks: %s", rec.Body)
	}
}

// TestSessionCookieSecureBehindProxy keeps the Secure flag decision on
// forwarded proto (Probross terminates TLS in front of us).
func TestSessionCookieSecureBehindProxy(t *testing.T) {
	env := newTestRouterCfg(t, translate.ProviderFake, true)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"login":"tester","password":"secret1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https, http")
	rec := env.serveRaw(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	found := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			found = true
			if !c.Secure {
				t.Error("cookie behind https proxy must be Secure")
			}
		}
	}
	if !found {
		t.Fatal("no session cookie")
	}

	// direct plain-http login must not set Secure
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"login":"tester","password":"secret1"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = env.serveRaw(req)
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie && c.Secure {
			t.Error("cookie over plain http must not be Secure")
		}
	}
}
