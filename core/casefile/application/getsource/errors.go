package getsource

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery   = failure.New("invalid get source query", failure.Validation)
	ErrSourceNotFound = failure.New("source not found", failure.NotFound)
)
