package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

type PleadingRepository interface {
	Save(ctx context.Context, pleading aggregates.Pleading) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.PleadingID) (aggregates.Pleading, error)
}
