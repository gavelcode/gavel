package apitoken

import (
	"fmt"

	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	ErrInvalid           = failure.New("invalid api token", failure.Validation)
	ErrAlreadyRevoked    = fmt.Errorf("%w: token is already revoked", ErrInvalid)
	ErrScopeNotGrantable = failure.New("scope cannot be granted to this role", failure.Forbidden)
)
