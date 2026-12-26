package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type GavelspaceRepository interface {
	Save(ctx context.Context, gavelspace aggregates.Gavelspace) error
	FindByName(ctx context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error)
	Delete(ctx context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) error
}
