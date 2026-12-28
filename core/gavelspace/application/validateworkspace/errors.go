package validateworkspace

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid validateworkspace query", failure.Validation)
