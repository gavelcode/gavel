package revoketoken

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand      = failure.New("invalid revoke token command", failure.Validation)
	ErrTokenOfSomebodyElse = failure.New("token not found", failure.NotFound)
)
