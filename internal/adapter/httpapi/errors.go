package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// apiError is the single error envelope for the whole API.
type apiError struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	codeValidation   = "validation"
	codeNotFound     = "not_found"
	codeDuplicate    = "duplicate"
	codeUnavailable  = "unavailable"
	codeInternal     = "internal"
	codeUnauthorized = "unauthorized"
	codeForbidden    = "forbidden"
)

// writeError maps a domain error onto the unified JSON envelope.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrValidation):
		writeJSON(w, http.StatusBadRequest, apiError{errorBody{codeValidation, humanMessage(err, domain.ErrValidation)}})
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, apiError{errorBody{codeNotFound, "not found"}})
	case errors.Is(err, domain.ErrDuplicate):
		writeJSON(w, http.StatusConflict, apiError{errorBody{codeDuplicate, humanMessage(err, domain.ErrDuplicate)}})
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, apiError{errorBody{codeUnauthorized, humanMessage(err, domain.ErrUnauthorized)}})
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, apiError{errorBody{codeForbidden, humanMessage(err, domain.ErrForbidden)}})
	case errors.Is(err, domain.ErrUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, apiError{errorBody{codeUnavailable, humanMessage(err, domain.ErrUnavailable)}})
	default:
		// Unexpected errors are logged without user content (card text, titles).
		slog.Error("internal error", "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{errorBody{codeInternal, "internal error"}})
	}
}

// humanMessage strips the "duplicate: " / "validation error: " prefix that
// errors.Is-style wrapping adds to messages shown to the user.
func humanMessage(err, base error) string {
	return strings.TrimPrefix(err.Error(), base.Error()+": ")
}

// writeValidation writes a plain validation message (no domain error needed).
func writeValidation(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, apiError{errorBody{codeValidation, msg}})
}

// decodeJSON reads a JSON request body into dst with strict field checking.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

const maxBodyBytes = 1 << 20 // 1 MiB is plenty for every endpoint here
