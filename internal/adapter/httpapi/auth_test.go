package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MrQwerty13/Card_N_Learning/internal/port"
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

func TestAuthMeAndLogout(t *testing.T) {
	env := newTestRouter(t)

	// anonymous
	rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"logged_in":false`) {
		t.Errorf("anonymous me = %s", rec.Body)
	}

	// default session (created in newTestRouter)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec = env.serve(req, env.cookieValue)
	body := rec.Body.String()
	if !strings.Contains(body, `"logged_in":true`) || !strings.Contains(body, `"login":"tester"`) {
		t.Errorf("logged me = %s", body)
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

func TestAuthStateMismatchRedirect(t *testing.T) {
	env := newTestRouter(t)

	// Begin to obtain a real state + cookie, then replay with a forged state.
	rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/auth/yandex", nil))
	var stateCK *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == stateCookie {
			stateCK = c
		}
	}
	if stateCK == nil {
		t.Fatal("no state cookie")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/callback?code=x&state=forged", nil)
	req.AddCookie(stateCK)
	rec = env.serveRaw(req)
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusFound || !strings.Contains(loc, "/#/login?error=state") {
		t.Fatalf("callback = %d %q, want redirect with error=state", rec.Code, loc)
	}
	// no session was issued
	if rec := env.serveRaw(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)); !strings.Contains(rec.Body.String(), `"logged_in":false`) {
		t.Errorf("me = %s", rec.Body)
	}
}

func TestAuthNotConfigured(t *testing.T) {
	// Deps without Auth → login endpoints report the misconfiguration.
	mux := New(Deps{})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/yandex", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("yandex = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "not configured") {
		t.Errorf("body = %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"logged_in":false`) {
		t.Errorf("me without auth service = %d %s", rec.Code, rec.Body)
	}
}

func TestUserIsolation(t *testing.T) {
	env := newTestRouter(t)

	// user A (default, id 1) creates data
	if rec := env.do(http.MethodPost, "/api/decks", createDeckReq{Title: "A deck", Language: "en"}); rec.Code != http.StatusCreated {
		t.Fatalf("create deck: %s", rec.Body)
	}
	env.do(http.MethodPost, "/api/decks/1/cards", createCardReq{Word: "cat", Translation: "кот"})

	// user B logs in from the same browser instance
	cookieB := env.loginAs(port.OAuthProfile{ID: "yandex-other", Login: "other", DisplayName: "Другой"})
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

func TestAuthRedirectBehindProxy(t *testing.T) {
	env := newTestRouter(t)

	// Probross-style tunnel: public HTTPS host arrives only in forwarded
	// headers, and Proto may be a proxy chain ("https, http").
	req := httptest.NewRequest(http.MethodGet, "/api/auth/yandex", nil)
	req.Header.Set("X-Forwarded-Proto", "https, http")
	req.Header.Set("X-Forwarded-Host", "demo.probross.ru")
	rec := env.serveRaw(req)
	loc := rec.Header().Get("Location")
	const want = "redirect_uri=https%3A%2F%2Fdemo.probross.ru%2Fapi%2Fauth%2Fcallback"
	if !strings.Contains(loc, want) {
		t.Errorf("Location = %q, want %q inside", loc, want)
	}

	// A direct request keeps the plain-http callback on its own Host.
	req = httptest.NewRequest(http.MethodGet, "/api/auth/yandex", nil)
	rec = env.serveRaw(req)
	if loc = rec.Header().Get("Location"); !strings.Contains(loc, "redirect_uri=http%3A%2F%2Fexample.com%2Fapi%2Fauth%2Fcallback") {
		t.Errorf("direct Location = %q", loc)
	}
}
