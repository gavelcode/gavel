package service

import (
	"context"

	"github.com/usegavel/gavel/core/domain/iam/model/tenant"
	"github.com/usegavel/gavel/core/gavelspace/domain/model"
)

type GavelspaceRepository interface {
	Save(ctx context.Context, gavelspace model.Gavelspace) error
	FindByName(ctx context.Context, tenantID tenant.TenantID, name model.GavelspaceID) (model.Gavelspace, error)
}
