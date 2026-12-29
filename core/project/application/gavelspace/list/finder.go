package list

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	List(ctx context.Context, tenantID tenant.TenantID, limit, offset int) ([]GavelspaceSummary, int, error)
}
