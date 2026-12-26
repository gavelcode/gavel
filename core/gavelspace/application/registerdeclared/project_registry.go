package registerdeclared

import (
	"context"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Registered struct {
	ID  string
	Key string
}

type ProjectRegistry interface {
	Register(ctx context.Context, tenantID tenant.TenantID, declared declaredproject.Project) (Registered, error)
}
