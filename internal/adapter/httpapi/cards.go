package httpapi

import (
	"net/http"
)

// GET /api/decks/{id}/cards?q=
func (a *api) listCards(w http.ResponseWriter, r *http.Request) {
	deckID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	cards, err := a.cards.List(r.Context(), userID(r), deckID, r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]cardJSON, 0, len(cards))
	for _, c := range cards {
		out = append(out, toCardJSON(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"cards": out})
}

// POST /api/decks/{id}/cards
func (a *api) createCard(w http.ResponseWriter, r *http.Request) {
	deckID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req createCardReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}
	card, err := a.cards.Add(r.Context(), userID(r), deckID,
		req.Word, req.Translation, req.Example, req.Note)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCardJSON(card))
}

// PATCH /api/cards/{id}
func (a *api) updateCard(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req updateCardReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}
	card, err := a.cards.Update(r.Context(), userID(r), cardID, req.toDomain())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCardJSON(card))
}

// DELETE /api/cards/{id}
func (a *api) deleteCard(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := a.cards.Delete(r.Context(), userID(r), cardID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
