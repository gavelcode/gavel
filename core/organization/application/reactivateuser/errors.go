package reactivateuser

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid reactivate user command", failure.Validation)
