package createuser

import (
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	ErrInvalidCommand        = failure.New("invalid create user command", failure.Validation)
	ErrMemberWithoutPassword = unfinishedmember.ErrMemberWithoutPassword
)
