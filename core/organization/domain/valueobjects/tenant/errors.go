package tenant

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidTenant = failure.New("invalid tenant", failure.Validation)
)
