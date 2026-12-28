package memberbyid

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidQuery   = failure.New("invalid member by id query", failure.Validation)
	ErrUserNotFound   = user.ErrUserNotFound
	ErrTenantNotFound = tenant.ErrTenantNotFound
)
