package getid

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	IDOf(ctx context.Context, tenantID tenant.TenantID, key string) (string, error)
}
