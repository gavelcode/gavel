package standing

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidStanding = failure.New("invalid standing", failure.Validation)
