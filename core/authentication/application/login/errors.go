package login

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand     = failure.New("invalid login command", failure.Validation)
	ErrInvalidCredentials = failure.New("invalid credentials, or too many attempts: try again in 15 minutes", failure.Validation)
)
