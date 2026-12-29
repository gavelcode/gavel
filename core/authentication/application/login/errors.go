package login

import (
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand     = failure.New("invalid login command", failure.Validation)
	ErrInvalidCredentials = failure.New(failure.Message("invalid credentials, or too many attempts: "+passwordcredential.LockAdvice()), failure.Validation)
)
