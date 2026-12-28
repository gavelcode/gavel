package logout

import (
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand  = failure.New("invalid logout command", failure.Validation)
	ErrSessionNotFound = session.ErrNotFound
	ErrAlreadyEnded    = sessionvo.ErrAlreadyRevoked
)
