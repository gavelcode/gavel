package aggregates

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrProjectNotFound    = failure.New("project not found", failure.NotFound)
	ErrGavelspaceNotFound = failure.New("gavelspace not found", failure.NotFound)
)
