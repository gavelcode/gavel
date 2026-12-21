package toolexecution

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidFailure = failure.New("invalid tool execution failure", failure.Validation)
)
