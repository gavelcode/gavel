package session

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalid = failure.New("invalid session", failure.Validation)
)
