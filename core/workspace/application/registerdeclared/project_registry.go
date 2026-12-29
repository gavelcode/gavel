package registerdeclared

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

type Registered struct {
	ID  string
	Key string
}

type ProjectRegistry interface {
	Register(ctx context.Context, tenantID tenant.TenantID, declared declaredproject.Project) (Registered, error)
}
