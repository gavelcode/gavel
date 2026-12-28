package tenant

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidTenant = failure.New("invalid tenant", failure.Validation)
)
