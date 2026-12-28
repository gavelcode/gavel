package resetpassword

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid reset password command", failure.Validation)
	ErrOwnPassword    = failure.New("your own password is changed with your own password change, which asks for the current password", failure.Conflict)
)
