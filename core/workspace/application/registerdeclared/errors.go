package registerdeclared

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid register declared projects command", failure.Validation)
