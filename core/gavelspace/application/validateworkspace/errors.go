package validateworkspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid validateworkspace query", failure.Validation)
