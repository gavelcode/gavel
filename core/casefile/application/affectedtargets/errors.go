package affectedtargets

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid affectedtargets query", failure.Validation)
