package listfindings

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	List(ctx context.Context, tenantID tenant.TenantID, filters Filters, limit, offset int) ([]FindingView, int, error)
}
