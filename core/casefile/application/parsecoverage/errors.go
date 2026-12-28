package parsecoverage

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery  = failure.New("invalid parse coverage query", failure.Validation)
	ErrUnknownFormat = failure.New("unknown coverage format", failure.Validation)
	ErrParseFailed   = failure.New("coverage parse failed", failure.Validation)
)
