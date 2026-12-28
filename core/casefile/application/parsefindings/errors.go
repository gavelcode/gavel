package parsefindings

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery  = failure.New("invalid parse findings query", failure.Validation)
	ErrUnknownFormat = failure.New("unknown findings format", failure.Validation)
	ErrParseFailed   = failure.New("findings parse failed", failure.Validation)
)
