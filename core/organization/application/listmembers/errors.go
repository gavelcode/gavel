package listmembers

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid list members query", failure.Validation)
