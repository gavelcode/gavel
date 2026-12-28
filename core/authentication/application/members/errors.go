package members

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrMemberNotFound = failure.New("member not found", failure.NotFound)
	ErrTenantNotFound = failure.New("tenant not found", failure.NotFound)
	ErrEmailTaken     = failure.New("email already in use", failure.Conflict)
	ErrSlugTaken      = failure.New("tenant slug already taken", failure.Conflict)
)
