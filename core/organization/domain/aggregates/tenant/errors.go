package tenant

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrTenantNotFound = failure.New("tenant not found", failure.NotFound)
	ErrSlugTaken      = failure.New("tenant slug already taken", failure.Conflict)
)
