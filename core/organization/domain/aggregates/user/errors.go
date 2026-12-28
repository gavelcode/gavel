package user

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrUserNotFound      = failure.New("user not found", failure.NotFound)
	ErrEmailAlreadyInUse = failure.New("email already in use", failure.Conflict)
	ErrLastAdministrator = failure.New("the organization would be left without an administrator", failure.Conflict)
	ErrNoPasswordYet     = failure.New("this person has no password yet: give them a temporary one, and they become active", failure.Conflict)
	ErrConcurrentUpdate  = failure.New("user was changed by someone else", failure.Conflict)
)
