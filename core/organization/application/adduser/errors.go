package adduser

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	ErrInvalidCommand    = failure.New("invalid add user command", failure.Validation)
	ErrEmailAlreadyInUse = user.ErrEmailAlreadyInUse
)
