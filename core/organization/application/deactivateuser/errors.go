package deactivateuser

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid deactivate user command", failure.Validation)
