// Package translate contains port.Translator implementations.
package translate

import (
	"fmt"
	"net/http"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// Provider names accepted by TRANSLATE_PROVIDER.
const (
	ProviderMyMemory = "mymemory"
	ProviderNone     = "none"
	ProviderFake     = "fake"
)

// New returns the translator for the configured provider name.
func New(provider string, client *http.Client) (port.Translator, string, error) {
	switch provider {
	case ProviderMyMemory:
		if client == nil {
			client = &http.Client{Timeout: 5 * time.Second}
		}
		return &MyMemory{client: client}, ProviderMyMemory, nil
	case ProviderNone:
		return noneTranslator{}, ProviderNone, nil
	case ProviderFake:
		return fakeTranslator{}, ProviderFake, nil
	default:
		return nil, "", fmt.Errorf("translate: unknown provider %q", provider)
	}
}
