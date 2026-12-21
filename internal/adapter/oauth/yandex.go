// Package oauth implements external identity providers.
package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

const (
	yandexAuthorizeURL = "https://oauth.yandex.ru/authorize"
	yandexTokenURL     = "https://oauth.yandex.ru/token"
	yandexUserInfoURL  = "https://oauth.yandex.ru/userinfo"
)

// Yandex talks to Yandex OAuth 2.0 (the only supported provider).
type Yandex struct {
	clientID     string
	clientSecret string
	http         *http.Client
}

// NewYandex creates the Yandex provider.
func NewYandex(clientID, clientSecret string) *Yandex {
	return &Yandex{
		clientID:     clientID,
		clientSecret: clientSecret,
		http:         &http.Client{Timeout: 10 * time.Second},
	}
}

// AuthURL builds the browser redirect to the Yandex consent page.
func (y *Yandex) AuthURL(state, redirectURI string) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {y.clientID},
		"redirect_uri":  {redirectURI},
		"state":         {state},
		"scope":         {"login:info login:email"},
	}
	return yandexAuthorizeURL + "?" + q.Encode()
}

// Exchange trades the authorization code for an access token.
func (y *Yandex) Exchange(ctx context.Context, code, redirectURI string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {y.clientID},
		"client_secret": {y.clientSecret},
		"redirect_uri":  {redirectURI},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, yandexTokenURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := y.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: token endpoint: %v", domain.ErrUnavailable, err)
	}
	defer resp.Body.Close()

	var out struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := decodeJSON(resp, &out); err != nil {
		return "", fmt.Errorf("%w: token response: %v", domain.ErrUnavailable, err)
	}
	if out.Error != "" {
		return "", fmt.Errorf("%w: token: %s (%s)", domain.ErrUnavailable,
			out.Error, out.ErrorDescription)
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("%w: token: empty access_token", domain.ErrUnavailable)
	}
	return out.AccessToken, nil
}

// Profile fetches the identity behind an access token.
func (y *Yandex) Profile(ctx context.Context, accessToken string) (port.OAuthProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, yandexUserInfoURL, nil)
	if err != nil {
		return port.OAuthProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := y.http.Do(req)
	if err != nil {
		return port.OAuthProfile{}, fmt.Errorf("%w: userinfo: %v", domain.ErrUnavailable, err)
	}
	defer resp.Body.Close()

	var out struct {
		Sub          string `json:"sub"`
		ID           any    `json:"id"`
		Login        string `json:"login"`
		Name         string `json:"name"`
		DisplayName  string `json:"display_name"`
		DefaultEmail string `json:"default_email"`
		Email        string `json:"email"`
	}
	if err := decodeJSON(resp, &out); err != nil {
		return port.OAuthProfile{}, fmt.Errorf("%w: userinfo response: %v", domain.ErrUnavailable, err)
	}
	p := port.OAuthProfile{
		ID:          out.Sub,
		Login:       out.Login,
		DisplayName: out.DisplayName,
		Email:       firstNonEmpty(out.DefaultEmail, out.Email),
	}
	if p.ID == "" {
		// Some responses carry a numeric id instead of "sub".
		if n, ok := out.ID.(float64); ok {
			p.ID = fmt.Sprintf("%.0f", n)
		}
	}
	if p.DisplayName == "" {
		p.DisplayName = out.Name
	}
	if p.ID == "" {
		return port.OAuthProfile{}, fmt.Errorf("%w: userinfo: no subject id", domain.ErrUnavailable)
	}
	if p.Login == "" {
		p.Login = p.ID
	}
	return p, nil
}

func decodeJSON(resp *http.Response, dst any) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	return json.Unmarshal(body, dst)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
