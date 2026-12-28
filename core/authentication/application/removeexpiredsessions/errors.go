package removeexpiredsessions

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid remove expired sessions command", failure.Validation)
