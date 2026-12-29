package adduser

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand    = failure.New("invalid add user command", failure.Validation)
	ErrEmailAlreadyInUse = user.ErrEmailAlreadyInUse
	ErrTenantNotFound    = tenant.ErrTenantNotFound
)
