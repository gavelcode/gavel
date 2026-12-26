package password

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalid = failure.New("invalid password", failure.Validation)
