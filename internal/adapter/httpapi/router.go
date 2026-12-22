package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/auth"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
	"github.com/MrQwerty13/Card_N_Learning/web"
)

// Deps are the dependencies of the HTTP layer. Handlers talk only to
// usecases — never to repositories directly.
type Deps struct {
	Decks     *usecase.DeckService
	Cards     *usecase.CardService
	Translate *usecase.TranslateService
	Imports   *usecase.ImportService
	Study     *usecase.StudyService
	Stats     *usecase.StatsService
	Backup    *usecase.BackupService
	Auth      *usecase.AuthService
	// YandexRedirectURI optionally overrides the OAuth callback URL;
	// empty means "derive from the incoming request".
	YandexRedirectURI string
	Clock             port.Clock
}

type api struct {
	decks        *usecase.DeckService
	cards        *usecase.CardService
	translate    *usecase.TranslateService
	imports      *usecase.ImportService
	study        *usecase.StudyService
	stats        *usecase.StatsService
	backup       *usecase.BackupService
	auth         *usecase.AuthService
	authRedirect string
	clock        port.Clock
}

// New builds the HTTP router with all API routes registered.
// The returned handler wraps every /api route (except health and the
// auth flow) in the session check.
func New(deps Deps) http.Handler {
	a := &api{
		decks: deps.Decks, cards: deps.Cards, translate: deps.Translate,
		imports: deps.Imports, study: deps.Study, stats: deps.Stats,
		backup: deps.Backup, auth: deps.Auth, authRedirect: deps.YandexRedirectURI,
		clock: deps.Clock,
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/auth/yandex", a.authBegin)
	mux.HandleFunc("GET /api/auth/callback", a.authCallback)
	mux.HandleFunc("GET /api/auth/me", a.authMe)
	mux.HandleFunc("POST /api/auth/logout", a.authLogout)

	mux.HandleFunc("GET /api/decks", a.listDecks)
	mux.HandleFunc("POST /api/decks", a.createDeck)
	mux.HandleFunc("PATCH /api/decks/{id}", a.renameDeck)
	mux.HandleFunc("DELETE /api/decks/{id}", a.deleteDeck)

	mux.HandleFunc("GET /api/decks/{id}/cards", a.listCards)
	mux.HandleFunc("POST /api/decks/{id}/cards", a.createCard)
	mux.HandleFunc("PATCH /api/cards/{id}", a.updateCard)
	mux.HandleFunc("DELETE /api/cards/{id}", a.deleteCard)

	mux.HandleFunc("GET /api/translate", a.handleTranslate)

	mux.HandleFunc("POST /api/decks/{id}/import/preview", a.importPreview)
	mux.HandleFunc("POST /api/decks/{id}/import/commit", a.importCommit)

	mux.HandleFunc("GET /api/study/queue", a.studyQueue)
	mux.HandleFunc("POST /api/study/answers", a.submitAnswers)

	mux.HandleFunc("GET /api/stats", a.getStats)

	mux.HandleFunc("GET /api/export", a.exportData)
	mux.HandleFunc("POST /api/import", a.importData)

	// SPA static files (index.html, style.css, app.js) embedded via web.FS.
	// Requests for Yandex SmartCaptcha assets (captcha_smart_*.js/css) that
	// some clients inject into this origin are answered with inert stubs:
	// the app never loads them, and a text/plain 404 would be refused by
	// browsers under X-Content-Type-Options: nosniff, spamming the console.
	static := http.FileServer(http.FS(web.FS))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/captcha_smart") {
			ct := "application/javascript; charset=utf-8"
			if strings.HasSuffix(r.URL.Path, ".css") {
				ct = "text/css; charset=utf-8"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "public, max-age=86400")
			_, _ = io.WriteString(w, "/* stub: this app does not use captcha assets */\n")
			return
		}
		static.ServeHTTP(w, r)
	}))

	return a.requireSession(mux)
}

// userID is the single place where the HTTP layer resolves the current user.
// The session middleware has already validated the cookie and put the id
// into the request context.
func userID(r *http.Request) int64 {
	return auth.CurrentUser(r.Context())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
