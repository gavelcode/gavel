package revoketoken

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid revoke token command", failure.Validation)
	ErrUnauthorized   = failure.New("token does not belong to caller", failure.Conflict)
)
