package toolexecution

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidFailure = failure.New("invalid tool execution failure", failure.Validation)
)
