package listfindingsbyfile

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid findings by file query", failure.Validation)
