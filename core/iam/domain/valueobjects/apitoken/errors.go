package apitoken

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalid            = failure.New("invalid api token", failure.Validation)
	ErrScopeRequiresAdmin = failure.New("only administrators can create tokens with this scope", failure.Forbidden)
)
