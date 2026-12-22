package standing

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidStanding = failure.New("invalid standing", failure.Validation)
