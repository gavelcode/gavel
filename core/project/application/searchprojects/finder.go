package searchprojects

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	FindOrderedByName(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]Match, error)
}
