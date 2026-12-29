package listfindings

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery   = failure.New("invalid finding list query", failure.Validation)
	ErrUnknownProject = failure.New("project not found", failure.NotFound)
	ErrUnknownRun     = failure.New("case file not found", failure.NotFound)
)
