package user

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrUserNotFound      = failure.New("user not found", failure.NotFound)
	ErrEmailAlreadyInUse = failure.New("email already in use", failure.Conflict)
	ErrLastAdministrator = failure.New("the organization would be left without an administrator", failure.Conflict)
	ErrConcurrentUpdate  = failure.New("user was changed by someone else", failure.Conflict)
)
