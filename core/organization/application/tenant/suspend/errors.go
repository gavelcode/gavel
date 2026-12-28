package suspend

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid suspend tenant command", failure.Validation)
