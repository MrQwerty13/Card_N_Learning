package httpapi

import (
	"net/http"
	"strconv"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// GET /api/decks
func (a *api) listDecks(w http.ResponseWriter, r *http.Request) {
	decks, err := a.decks.List(r.Context(), userID(r))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]deckJSON, 0, len(decks))
	for _, d := range decks {
		out = append(out, toDeckJSON(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"decks": out})
}

// POST /api/decks
func (a *api) createDeck(w http.ResponseWriter, r *http.Request) {
	var req createDeckReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}
	lang, err := domain.ParseLanguage(req.Language)
	if err != nil || !lang.ValidStudy() {
		writeValidation(w, "language must be one of: en, fr, de")
		return
	}
	deck, err := a.decks.Create(r.Context(), userID(r), req.Title, lang)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toDeckBriefJSON(deck))
}

// PATCH /api/decks/{id}
func (a *api) renameDeck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req renameDeckReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}
	if err := a.decks.Rename(r.Context(), userID(r), id, req.Title); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/decks/{id}
func (a *api) deleteDeck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := a.decks.Delete(r.Context(), userID(r), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pathID parses a numeric path parameter; writes an error response on failure.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeValidation(w, "invalid "+name)
		return 0, false
	}
	return id, true
}
