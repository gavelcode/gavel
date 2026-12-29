package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type GavelspaceRepository interface {
	Save(ctx context.Context, gavelspace gavelspaceagg.Gavelspace) error
	FindByName(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) (gavelspaceagg.Gavelspace, error)
	Delete(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) error
}
