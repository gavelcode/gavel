package updatedefaultbranch

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid update default branch command", failure.Validation)
