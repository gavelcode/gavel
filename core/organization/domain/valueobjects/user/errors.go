package user

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidUser  = failure.New("invalid user", failure.Validation)
	ErrInvalidEmail = failure.New("invalid email", failure.Validation)
)
