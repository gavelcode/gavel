package sendtoserver

import (
	"errors"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var ErrInvalidCommand = failure.New("invalid sendtoserver command", failure.Validation)

var (
	ErrProjectNotFound      = errors.New("project not found on the server")
	ErrGateAlreadySet       = errors.New("the project already has a quality gate on the server")
	ErrProjectAlreadyExists = errors.New("the project already exists on the server")
	ErrForbidden            = errors.New("the server refused the token")
	ErrNotAuthenticated     = errors.New("the server does not know who asks")
)
