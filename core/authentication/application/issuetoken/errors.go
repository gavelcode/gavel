package issuetoken

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand     = failure.New("invalid issue token command", failure.Validation)
	ErrPasswordMustChange = failure.New("the password must be changed before a token can be created", failure.Forbidden)
)
