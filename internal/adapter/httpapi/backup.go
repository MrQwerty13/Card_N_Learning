package httpapi

import (
	"fmt"
	"net/http"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

// GET /api/export — full backup as a downloadable JSON file.
func (a *api) exportData(w http.ResponseWriter, r *http.Request) {
	b, err := a.backup.Export(r.Context(), userID(r))
	if err != nil {
		writeError(w, err)
		return
	}
	filename := fmt.Sprintf("cards_n_learning_%s.json",
		a.clock.Now().Format("2006-01-02"))
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%q", filename))
	writeJSON(w, http.StatusOK, b)
}

// POST /api/import?mode=merge|replace — body is the exported file itself.
func (a *api) importData(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = usecase.ImportMerge
	}
	var b domain.Backup
	if err := decodeJSON(w, r, &b); err != nil {
		writeValidation(w, "invalid backup file: "+err.Error())
		return
	}
	res, err := a.backup.Import(r.Context(), userID(r), b, mode)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":             mode,
		"decks_created":    res.DecksCreated,
		"decks_merged":     res.DecksMerged,
		"cards_created":    res.CardsCreated,
		"cards_skipped":    res.CardsSkipped,
		"reviews_imported": res.ReviewsImported,
	})
}
