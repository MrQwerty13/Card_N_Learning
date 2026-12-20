package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// TranslateProviderTimeout is the hard limit for one provider request.
const TranslateProviderTimeout = 5 * time.Second

// MaxTranslateTextLen mirrors the provider's per-request limit (MyMemory
// accepts up to 500 bytes of source text).
const MaxTranslateTextLen = 500

// TranslateService implements the translate usecase (F5): cache first,
// provider second, never letting provider failures break the app.
type TranslateService struct {
	cache      port.TranslationCache
	translator port.Translator
	clock      port.Clock
	provider   string
	timeout    time.Duration
}

// NewTranslateService creates a TranslateService. timeout <= 0 falls back
// to TranslateProviderTimeout.
func NewTranslateService(cache port.TranslationCache, translator port.Translator, provider string, clock port.Clock, timeout time.Duration) *TranslateService {
	if timeout <= 0 {
		timeout = TranslateProviderTimeout
	}
	return &TranslateService{
		cache: cache, translator: translator, provider: provider, clock: clock, timeout: timeout,
	}
}

// Translate returns the translation of text. It reports whether the result
// came from the persistent cache. Provider errors are returned as
// domain.ErrUnavailable so the UI can ask for manual input.
func (s *TranslateService) Translate(ctx context.Context, text string, from, to domain.Language) (port.Translation, bool, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return port.Translation{}, false, fmt.Errorf("%w: text to translate must not be empty", domain.ErrValidation)
	}
	if len(text) > MaxTranslateTextLen {
		return port.Translation{}, false, fmt.Errorf("%w: text is longer than %d bytes", domain.ErrValidation, MaxTranslateTextLen)
	}
	if !from.Valid() || !to.Valid() {
		return port.Translation{}, false, fmt.Errorf("%w: unknown language", domain.ErrValidation)
	}
	if from == to {
		return port.Translation{}, false, fmt.Errorf("%w: source and target languages must differ", domain.ErrValidation)
	}

	key := domain.NormalizeCacheKey(text)
	if result, ok, err := s.cache.Get(ctx, from, to, key); err == nil && ok {
		return port.Translation{Text: result, Provider: "cache"}, true, nil
	}
	// A cache error must not block translation — fall through to the provider.

	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	tr, err := s.translator.Translate(reqCtx, text, from, to)
	if err != nil {
		return port.Translation{}, false, fmt.Errorf("%w: %v", domain.ErrUnavailable, err)
	}

	// Caching is best-effort: a cache write failure does not fail the request.
	_ = s.cache.Put(ctx, from, to, key, tr.Text, tr.Provider, s.clock.Now())
	return tr, false, nil
}
