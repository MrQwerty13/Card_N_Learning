package httpapi

import (
	"net/http"

	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

type importPreviewReq struct {
	Text string `json:"text"`
}

type importRowJSON struct {
	Word           string `json:"word"`
	Translation    string `json:"translation"`
	HasTranslation bool   `json:"has_translation"`
	Selected       bool   `json:"selected"`
	Duplicate      bool   `json:"duplicate"`
	Error          string `json:"error,omitempty"`
}

type importCommitRowJSON struct {
	Word        string `json:"word"`
	Translation string `json:"translation"`
}

type importCommitReq struct {
	Rows []importCommitRowJSON `json:"rows"`
}

// POST /api/decks/{id}/import/preview
func (a *api) importPreview(w http.ResponseWriter, r *http.Request) {
	deckID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req importPreviewReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}
	rows, err := a.imports.Preview(r.Context(), userID(r), deckID, req.Text)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]importRowJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, importRowJSON{
			Word: row.Word, Translation: row.Translation,
			HasTranslation: row.HasTranslation, Selected: row.Selected,
			Duplicate: row.Duplicate, Error: row.Error,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": out})
}

// POST /api/decks/{id}/import/commit
func (a *api) importCommit(w http.ResponseWriter, r *http.Request) {
	deckID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req importCommitReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}
	rows := make([]usecase.CommitRow, len(req.Rows))
	for i, row := range req.Rows {
		rows[i] = usecase.CommitRow{Word: row.Word, Translation: row.Translation}
	}
	n, err := a.imports.Commit(r.Context(), userID(r), deckID, rows)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"imported": n})
}
