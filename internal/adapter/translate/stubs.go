package translate

import (
	"context"
	"fmt"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// noneTranslator disables auto-translation (TRANSLATE_PROVIDER=none);
// the UI falls back to manual input with a clear message.
type noneTranslator struct{}

func (noneTranslator) Translate(_ context.Context, _ string, _, _ domain.Language) (port.Translation, error) {
	return port.Translation{}, fmt.Errorf("auto-translation is disabled (TRANSLATE_PROVIDER=none)")
}

// fakeTranslator is a deterministic provider for tests and demos.
type fakeTranslator struct{}

func (fakeTranslator) Translate(_ context.Context, text string, from, to domain.Language) (port.Translation, error) {
	return port.Translation{
		Text:     fmt.Sprintf("%s [%s→%s]", text, from, to),
		Provider: ProviderFake,
	}, nil
}
