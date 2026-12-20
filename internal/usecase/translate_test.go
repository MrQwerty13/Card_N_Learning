package usecase

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// fakeCache is an in-memory port.TranslationCache.
type fakeCache struct {
	mu sync.Mutex
	m  map[string]string
}

func newFakeCache() *fakeCache {
	return &fakeCache{m: map[string]string{}}
}

func cacheKey(from, to domain.Language, text string) string {
	return string(from) + "|" + string(to) + "|" + text
}

func (c *fakeCache) Get(_ context.Context, from, to domain.Language, text string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[cacheKey(from, to, text)]
	return v, ok, nil
}

func (c *fakeCache) Put(_ context.Context, from, to domain.Language, text, result, _ string, _ time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[cacheKey(from, to, text)] = result
	return nil
}

// countingTranslator counts provider calls and can be made to fail or hang.
type countingTranslator struct {
	mu    sync.Mutex
	calls int
	fail  bool
	delay time.Duration
}

func (t *countingTranslator) Translate(ctx context.Context, text string, from, to domain.Language) (port.Translation, error) {
	t.mu.Lock()
	t.calls++
	fail, delay := t.fail, t.delay
	t.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return port.Translation{}, ctx.Err()
		}
	}
	if fail {
		return port.Translation{}, errors.New("provider exploded")
	}
	return port.Translation{Text: text + "!", Provider: "counting"}, nil
}

func (t *countingTranslator) callCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.calls
}

func newTranslateService(tr port.Translator, cache port.TranslationCache, timeout time.Duration) *TranslateService {
	clock := &fakeClock{t: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	return NewTranslateService(cache, tr, "test", clock, timeout)
}

func TestTranslateCachesResults(t *testing.T) {
	ctx := context.Background()
	tr := &countingTranslator{}
	cache := newFakeCache()
	svc := newTranslateService(tr, cache, time.Second)

	got, cached, err := svc.Translate(ctx, " Hello ", domain.LangEN, domain.LangRU)
	if err != nil || cached {
		t.Fatalf("first call: cached=%v err=%v", cached, err)
	}
	if got.Text != "Hello!" {
		t.Errorf("text = %q", got.Text)
	}
	if tr.callCount() != 1 {
		t.Errorf("provider calls = %d", tr.callCount())
	}

	// second call: same word, different case → cache hit, no provider call
	got, cached, err = svc.Translate(ctx, "hello", domain.LangEN, domain.LangRU)
	if err != nil || !cached {
		t.Fatalf("second call: cached=%v err=%v", cached, err)
	}
	if got.Text != "Hello!" || got.Provider != "cache" {
		t.Errorf("cached result = %+v", got)
	}
	if tr.callCount() != 1 {
		t.Errorf("provider calls after cache hit = %d", tr.callCount())
	}
}

func TestTranslateProviderFailure(t *testing.T) {
	ctx := context.Background()
	tr := &countingTranslator{fail: true}
	svc := newTranslateService(tr, newFakeCache(), time.Second)

	_, _, err := svc.Translate(ctx, "hi", domain.LangEN, domain.LangRU)
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}

	// failures must not be cached: a later success goes to the provider
	tr.mu.Lock()
	tr.fail = false
	tr.mu.Unlock()
	got, cached, err := svc.Translate(ctx, "hi", domain.LangEN, domain.LangRU)
	if err != nil || cached || got.Text != "hi!" {
		t.Errorf("retry = %+v cached=%v err=%v", got, cached, err)
	}
}

func TestTranslateValidation(t *testing.T) {
	ctx := context.Background()
	svc := newTranslateService(&countingTranslator{}, newFakeCache(), time.Second)

	cases := []struct {
		name     string
		text     string
		from, to domain.Language
	}{
		{"empty", "", domain.LangEN, domain.LangRU},
		{"same languages", "hi", domain.LangEN, domain.LangEN},
		{"unknown from", "hi", "xx", domain.LangRU},
		{"unknown to", "hi", domain.LangEN, "yy"},
		{"too long", strings.Repeat("a", MaxTranslateTextLen+1), domain.LangEN, domain.LangRU},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := svc.Translate(ctx, c.text, c.from, c.to); !errors.Is(err, domain.ErrValidation) {
				t.Errorf("err = %v, want ErrValidation", err)
			}
		})
	}
}

func TestTranslateNoneProvider(t *testing.T) {
	ctx := context.Background()
	// noneTranslator-equivalent: a translator that always fails
	svc := newTranslateService(&countingTranslator{fail: true}, newFakeCache(), time.Second)
	_, _, err := svc.Translate(ctx, "hi", domain.LangEN, domain.LangRU)
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
	if !strings.Contains(err.Error(), "provider exploded") {
		t.Errorf("message = %q", err)
	}
}

func TestTranslateTimeout(t *testing.T) {
	ctx := context.Background()
	tr := &countingTranslator{delay: 200 * time.Millisecond}
	svc := newTranslateService(tr, newFakeCache(), 20*time.Millisecond)

	start := time.Now()
	_, _, err := svc.Translate(ctx, "hi", domain.LangEN, domain.LangRU)
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if elapsed := time.Since(start); elapsed > 150*time.Millisecond {
		t.Errorf("timeout did not fire quickly: %v", elapsed)
	}
}
