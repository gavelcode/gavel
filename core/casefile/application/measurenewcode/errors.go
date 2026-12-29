package measurenewcode

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery = failure.New("invalid measure new code query", failure.Validation)
)
