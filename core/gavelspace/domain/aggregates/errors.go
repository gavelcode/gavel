package aggregates

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrDuplicateTargetPattern = failure.New("duplicate target pattern", failure.Conflict)
	ErrProjectNotFound        = failure.New("project not found", failure.NotFound)
)
