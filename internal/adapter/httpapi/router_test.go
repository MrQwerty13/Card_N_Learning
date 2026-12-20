package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testRouter() *http.ServeMux {
	return New(Deps{})
}

func TestHealth(t *testing.T) {
	mux := testRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); body != `{"status":"ok"}`+"\n" {
		t.Errorf("body = %q", body)
	}
}

func TestUnknownAPINotFound(t *testing.T) {
	mux := testRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/nope", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestStaticSPA(t *testing.T) {
	mux := testRouter()

	// index.html is served at "/" and boots the SPA
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/ status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"app.js", "style.css", `id="app"`} {
		if !strings.Contains(body, want) {
			t.Errorf("/ body missing %q", want)
		}
	}

	// JS and CSS assets are served as well
	for path, want := range map[string]string{
		"/app.js":    "function route",
		"/style.css": "--accent",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s body missing %q", path, want)
		}
	}
}
