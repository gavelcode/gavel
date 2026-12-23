package apitoken

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalid           = failure.New("invalid api token", failure.Validation)
	ErrScopeNotGrantable = failure.New("scope cannot be granted to this role", failure.Forbidden)
)
