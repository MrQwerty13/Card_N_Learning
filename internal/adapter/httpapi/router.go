package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// Deps are the dependencies of the HTTP layer. Everything is an interface
// from port, so handlers never talk to the database directly.
type Deps struct {
	Decks   port.DeckRepository
	Cards   port.CardRepository
	Reviews port.ReviewRepository
	Cache   port.TranslationCache
	Clock   port.Clock
}

// New builds the HTTP router with all API routes registered.
func New(deps Deps) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
