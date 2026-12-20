package httpapi

import (
	"net/http"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// GET /api/translate?q=&from=&to=
func (a *api) handleTranslate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	from := domain.Language(r.URL.Query().Get("from"))
	to := domain.Language(r.URL.Query().Get("to"))

	tr, cached, err := a.translate.Translate(r.Context(), q, from, to)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"text":     tr.Text,
		"provider": tr.Provider,
		"cached":   cached,
	})
}
