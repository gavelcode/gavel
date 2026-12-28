package changeemail

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand    = failure.New("invalid change email command", failure.Validation)
	ErrEmailAlreadyInUse = user.ErrEmailAlreadyInUse
)
