package provisiontenant

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid provision tenant command", failure.Validation)
