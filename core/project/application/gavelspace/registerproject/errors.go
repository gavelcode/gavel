package registerproject

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid register project command", failure.Validation)
	ErrUnknownProject = failure.New("the project does not exist in this organization", failure.NotFound)
)
