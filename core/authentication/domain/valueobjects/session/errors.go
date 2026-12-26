package session

import (
	"fmt"

	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	ErrInvalid        = failure.New("invalid session", failure.Validation)
	ErrAlreadyRevoked = fmt.Errorf("%w: session is already revoked", ErrInvalid)
)
