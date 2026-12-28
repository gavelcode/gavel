package listmembers

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid list members query", failure.Validation)
