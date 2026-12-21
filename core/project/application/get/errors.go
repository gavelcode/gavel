package get

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid project get query", failure.Validation)
