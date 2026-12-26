package listmembers

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	Find(ctx context.Context, tenantID tenant.TenantID, text string, limit, offset int) ([]Member, int, error)
}
