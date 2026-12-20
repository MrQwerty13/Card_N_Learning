package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// MyMemory translates via the free, keyless MyMemory API
// (https://mymemory.translated.net/doc/spec.php): a single GET with the
// source text and the language pair — nothing else is sent to the provider.
type MyMemory struct {
	client *http.Client
	// baseURL is overridable in tests; empty means the production endpoint.
	baseURL string
}

const myMemoryURL = "https://api.mymemory.translated.net/get"

type myMemoryResponse struct {
	ResponseData struct {
		TranslatedText string `json:"translatedText"`
	} `json:"responseData"`
	ResponseStatus int    `json:"responseStatus"`
	ResponseDetail string `json:"responseDetails"`
}

// Translate implements port.Translator.
func (m *MyMemory) Translate(ctx context.Context, text string, from, to domain.Language) (port.Translation, error) {
	q := url.Values{}
	q.Set("q", text)
	q.Set("langpair", string(from)+"|"+string(to))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.endpoint()+"?"+q.Encode(), nil)
	if err != nil {
		return port.Translation{}, err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return port.Translation{}, fmt.Errorf("mymemory: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return port.Translation{}, fmt.Errorf("mymemory: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return port.Translation{}, fmt.Errorf("mymemory: unexpected status %d", resp.StatusCode)
	}

	var parsed myMemoryResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return port.Translation{}, fmt.Errorf("mymemory: decode response: %w", err)
	}
	translated := strings.TrimSpace(parsed.ResponseData.TranslatedText)
	if parsed.ResponseStatus != http.StatusOK || translated == "" {
		return port.Translation{}, fmt.Errorf("mymemory: %s", detailOr(parsed.ResponseDetail, "translation failed"))
	}
	// MyMemory signals quota/policy problems inside a 200 response.
	if strings.HasPrefix(translated, "MYMEMORY WARNING") {
		return port.Translation{}, fmt.Errorf("mymemory: %s", translated)
	}

	return port.Translation{Text: html.UnescapeString(translated), Provider: ProviderMyMemory}, nil
}

func detailOr(detail, fallback string) string {
	if strings.TrimSpace(detail) != "" {
		return strings.TrimSpace(detail)
	}
	return fallback
}

func (m *MyMemory) endpoint() string {
	if m.baseURL != "" {
		return m.baseURL
	}
	return myMemoryURL
}
