package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/auth"
	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

const (
	sessionCookie = "cnl_session"
	stateCookie   = "cnl_oauth_state"
	stateMaxAge   = 600 // seconds the OAuth state stays valid
)

// sessionMaxAge mirrors usecase.SessionTTL for the cookie (computed once).
var sessionMaxAge = int(usecase.SessionTTL.Seconds())

// GET /api/auth/yandex — redirect the browser to the Yandex consent page.
func (a *api) authBegin(w http.ResponseWriter, r *http.Request) {
	if !a.auth.Configured() {
		writeJSON(w, http.StatusServiceUnavailable, apiError{errorBody{
			codeUnavailable,
			"yandex oauth is not configured: set YANDEX_CLIENT_ID and YANDEX_CLIENT_SECRET",
		}})
		return
	}
	state, _ := auth.NewToken()
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookie,
		Value:    state,
		Path:     "/",
		MaxAge:   stateMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
	http.Redirect(w, r, a.auth.AuthURL(state, a.redirectURI(r)), http.StatusFound)
}

// GET /api/auth/callback — finish the flow, set the session, enter the app.
func (a *api) authCallback(w http.ResponseWriter, r *http.Request) {
	// The state cookie is single-use either way.
	expected := ""
	if c, err := r.Cookie(stateCookie); err == nil {
		expected = c.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})

	token, _, err := a.auth.Login(r.Context(),
		r.URL.Query().Get("code"), r.URL.Query().Get("state"),
		expected, a.redirectURI(r))
	if err != nil {
		http.Redirect(w, r, "/#/login?error="+oauthErrorTag(err), http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   sessionMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
	http.Redirect(w, r, "/#/decks", http.StatusFound)
}

// GET /api/auth/me — who am I (public; the SPA asks before rendering).
func (a *api) authMe(w http.ResponseWriter, r *http.Request) {
	configured := a.auth.Configured()
	if c, err := r.Cookie(sessionCookie); err == nil && a.auth != nil {
		if user, err := a.auth.Authorize(r.Context(), c.Value); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"logged_in":        true,
				"oauth_configured": configured,
				"user": map[string]any{
					"id":           user.ID,
					"login":        user.Login,
					"display_name": user.DisplayName,
					"email":        user.Email,
				},
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logged_in":        false,
		"oauth_configured": configured,
	})
}

// POST /api/auth/logout — drop the session and clear the cookie.
func (a *api) authLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && a.auth != nil {
		_ = a.auth.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// redirectURI is where Yandex sends the user back. Priority: an explicit
// override from config (required behind proxies that rewrite Host), then
// forwarded headers from the tunnel/reverse proxy (the public host only
// exists there behind Probross), then the request's own Host so any
// host:port the instance is reached on just works.
func (a *api) redirectURI(r *http.Request) string {
	if a.authRedirect != "" {
		return a.authRedirect
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	host := r.Host
	if fwd := forwardedValue(r.Header.Get("X-Forwarded-Host")); fwd != "" {
		host = fwd
	}
	return scheme + "://" + host + "/api/auth/callback"
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || forwardedValue(r.Header.Get("X-Forwarded-Proto")) == "https"
}

// forwardedValue picks the first entry of a possibly comma-separated
// X-Forwarded-* header (proxy chain), trimmed.
func forwardedValue(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// oauthErrorTag maps login failures to a short code for the login page.
func oauthErrorTag(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, domain.ErrValidation):
		return "state"
	case errors.Is(err, domain.ErrUnavailable):
		return "provider"
	default:
		return "login"
	}
}

// requireSession gates every /api route except health and the auth flow.
func (a *api) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") ||
			p == "/api/health" ||
			strings.HasPrefix(p, "/api/auth/") {
			next.ServeHTTP(w, r)
			return
		}
		if a.auth != nil {
			if c, err := r.Cookie(sessionCookie); err == nil {
				if user, err := a.auth.Authorize(r.Context(), c.Value); err == nil {
					ctx := auth.WithUser(r.Context(), user.ID)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}
		writeJSON(w, http.StatusUnauthorized, apiError{
			errorBody{"unauthorized", "login required"},
		})
	})
}
