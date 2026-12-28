package session

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalid        = failure.New("invalid session", failure.Validation)
	ErrAlreadyRevoked = fmt.Errorf("%w: session is already revoked", ErrInvalid)
)
