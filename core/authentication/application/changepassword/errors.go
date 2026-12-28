package changepassword

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand       = failure.New("invalid change password command", failure.Validation)
	ErrCurrentPasswordWrong = failure.New("current password incorrect, or too many attempts: try again in 15 minutes", failure.Validation)
)
