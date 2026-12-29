package get

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type ProjectRefs interface {
	RefsOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) ([]ProjectRefView, error)
}
