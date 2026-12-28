package password

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalid = failure.New("invalid password", failure.Validation)
