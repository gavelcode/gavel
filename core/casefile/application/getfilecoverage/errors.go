package getfilecoverage

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid file coverage query", failure.Validation)
