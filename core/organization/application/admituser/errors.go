package admituser

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand = failure.New("invalid admit user command", failure.Validation)
	ErrUserNotFound   = user.ErrUserNotFound
)
