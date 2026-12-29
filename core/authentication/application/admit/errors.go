package admit

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand  = failure.New("invalid admit command", failure.Validation)
	ErrUnauthenticated = failure.New("unauthenticated", failure.Validation)
)
