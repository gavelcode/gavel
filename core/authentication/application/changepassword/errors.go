package changepassword

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand       = failure.New("invalid change password command", failure.Validation)
	ErrCurrentPasswordWrong = failure.New("current password incorrect", failure.Validation)
)
