package sourcefile

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrUnsafePath      = failure.New("path must be a relative repository path", failure.Validation)
	ErrProjectNotFound = failure.New("project not found", failure.NotFound)
	ErrSourceNotFound  = failure.New("source not found", failure.NotFound)
)
