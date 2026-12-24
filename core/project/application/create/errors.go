package create

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid create project command", failure.Validation)
	ErrBlank          = failure.New("must not be empty", failure.Validation)
)
