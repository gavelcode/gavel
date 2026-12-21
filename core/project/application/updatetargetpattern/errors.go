package updatetargetpattern

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid update target pattern command", failure.Validation)
