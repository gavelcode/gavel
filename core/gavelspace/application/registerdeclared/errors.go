package registerdeclared

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid register declared projects command", failure.Validation)
