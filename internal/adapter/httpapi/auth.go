package httpapi

import (
	"net/http"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/auth"
	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

const sessionCookie = "cnl_session"

// sessionMaxAge mirrors usecase.SessionTTL for the cookie (computed once).
var sessionMaxAge = int(usecase.SessionTTL.Seconds())

// credentialsRequest is the shared body of register and login.
type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// POST /api/auth/register — create the (first) account and open a session.
func (a *api) authRegister(w http.ResponseWriter, r *http.Request) {
	if a.auth == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiError{errorBody{
			codeUnavailable, "auth is not configured",
		}})
		return
	}
	var req credentialsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body")
		return
	}
	token, user, err := a.auth.Register(r.Context(), req.Login, req.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, r, token)
	writeJSON(w, http.StatusCreated, map[string]any{
		"can_register": a.auth.CanRegister(r.Context()),
		"user":         userDTO(user),
	})
}

// POST /api/auth/login — verify the password and open a session.
func (a *api) authLogin(w http.ResponseWriter, r *http.Request) {
	if a.auth == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiError{errorBody{
			codeUnavailable, "auth is not configured",
		}})
		return
	}
	var req credentialsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body")
		return
	}
	token, user, err := a.auth.Login(r.Context(), req.Login, req.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{
		"can_register": a.auth.CanRegister(r.Context()),
		"user":         userDTO(user),
	})
}

// GET /api/auth/me — who am I (public; the SPA asks before rendering).
func (a *api) authMe(w http.ResponseWriter, r *http.Request) {
	canRegister := a.auth != nil && a.auth.CanRegister(r.Context())
	if c, err := r.Cookie(sessionCookie); err == nil && a.auth != nil {
		if user, err := a.auth.Authorize(r.Context(), c.Value); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"logged_in":    true,
				"can_register": canRegister,
				"user":         userDTO(user),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logged_in":    false,
		"can_register": canRegister,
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

// userDTO is the only user shape the API exposes (no password hash).
func userDTO(u domain.User) map[string]any {
	return map[string]any{"id": u.ID, "login": u.Login}
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   sessionMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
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
