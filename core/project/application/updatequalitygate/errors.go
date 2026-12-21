package updatequalitygate

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid update quality gate command", failure.Validation)
