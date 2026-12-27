package analyzetarget

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid analyzetarget command", failure.Validation)
