package domain

import "errors"

// Domain-level errors shared by usecases and adapters.
var (
	ErrNotFound   = errors.New("not found")
	ErrDuplicate  = errors.New("duplicate")
	ErrValidation = errors.New("validation error")
	// ErrUnavailable means an external service (e.g. the translation
	// provider) could not be reached; the UI falls back to manual input.
	ErrUnavailable = errors.New("service unavailable")
	// ErrUnauthorized means bad login/password (or no session).
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden means the action is not allowed right now
	// (e.g. registration is closed).
	ErrForbidden = errors.New("forbidden")
)
