package provisiontenant

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid provision tenant command", failure.Validation)
