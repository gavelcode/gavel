package list

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery   = failure.New("invalid casefile list query", failure.Validation)
	ErrUnknownProject = failure.New("project not found", failure.NotFound)
)
