package suspend

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid suspend tenant command", failure.Validation)
