package translate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func TestMyMemorySuccess(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responseData":{"translatedText":"привет &amp; мир"},"responseStatus":200}`))
	}))
	defer srv.Close()

	m := &MyMemory{client: srv.Client(), baseURL: srv.URL}
	tr, err := m.Translate(context.Background(), "Hello & world", domain.LangEN, domain.LangRU)
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	if tr.Text != "привет & мир" {
		t.Errorf("text = %q", tr.Text)
	}
	if tr.Provider != ProviderMyMemory {
		t.Errorf("provider = %q", tr.Provider)
	}

	// only the text and the language pair are sent — no extra parameters
	if len(gotQuery) != 2 || gotQuery.Get("q") == "" || gotQuery.Get("langpair") != "en|ru" {
		t.Errorf("query params = %v", gotQuery)
	}
}

func TestMyMemoryHTTPErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"server error", 500, "boom"},
		{"bad json", 200, "not-json"},
		{"provider status", 200, `{"responseData":{"translatedText":"x"},"responseStatus":403}`},
		{"quota warning", 200, `{"responseData":{"translatedText":"MYMEMORY WARNING: quota"},"responseStatus":200}`},
		{"empty translation", 200, `{"responseData":{"translatedText":""},"responseStatus":200}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			m := &MyMemory{client: srv.Client(), baseURL: srv.URL}
			if _, err := m.Translate(context.Background(), "hi", domain.LangEN, domain.LangRU); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestNewFactory(t *testing.T) {
	for _, name := range []string{ProviderMyMemory, ProviderNone, ProviderFake} {
		tr, got, err := New(name, nil)
		if err != nil || tr == nil || got != name {
			t.Errorf("New(%q) = %v, %q, %v", name, tr, got, err)
		}
	}
	if _, _, err := New("bogus", nil); err == nil {
		t.Error("unknown provider must fail")
	}
}

func TestNoneAndFakeTranslators(t *testing.T) {
	ctx := context.Background()

	none, _, _ := New(ProviderNone, nil)
	if _, err := none.Translate(ctx, "hi", domain.LangEN, domain.LangRU); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("none err = %v", err)
	}

	fake, _, _ := New(ProviderFake, nil)
	got, err := fake.Translate(ctx, "hi", domain.LangFR, domain.LangRU)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "hi [fr→ru]" || got.Provider != ProviderFake {
		t.Errorf("fake = %+v", got)
	}
}
