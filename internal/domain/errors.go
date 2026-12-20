package domain

import "errors"

// Domain-level errors shared by usecases and adapters.
var (
	ErrNotFound   = errors.New("not found")
	ErrDuplicate  = errors.New("duplicate")
	ErrValidation = errors.New("validation error")
)
