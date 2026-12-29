package changepassword

import (
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand       = failure.New("invalid change password command", failure.Validation)
	ErrCurrentPasswordWrong = failure.New(failure.Message("current password incorrect, or too many attempts: "+passwordcredential.LockAdvice()), failure.Validation)
)
