package tokenstanding

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid token standing query", failure.Validation)
