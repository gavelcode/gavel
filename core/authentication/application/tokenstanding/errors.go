package tokenstanding

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid token standing query", failure.Validation)
