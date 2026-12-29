package gavelspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrGavelspaceNotFound         = failure.New("gavelspace not found", failure.NotFound)
	ErrProjectNotRegistered       = failure.New("project is not in the gavelspace", failure.NotFound)
	ErrProjectAlreadyRegistered   = failure.New("project is already in the gavelspace", failure.Conflict)
	ErrProjectInAnotherGavelspace = failure.New("project belongs to another gavelspace", failure.Conflict)
	ErrNameTaken                  = failure.New("a gavelspace with that name already exists", failure.Conflict)
	ErrConcurrentUpdate           = failure.New("gavelspace was changed concurrently", failure.Conflict)
)
