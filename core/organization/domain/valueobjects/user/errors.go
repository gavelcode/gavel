package user

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidUser  = failure.New("invalid user", failure.Validation)
	ErrInvalidEmail = failure.New("invalid email", failure.Validation)

	ErrNotAllowedToManagePeople = failure.New("you may not manage people", failure.Forbidden)

	ErrNotAllowedToMakeAdministrators = failure.New("only an administrator who has signed in makes another administrator or gives them a password: a token cannot, whatever its scopes, so sign in and do it there", failure.Forbidden)
)
