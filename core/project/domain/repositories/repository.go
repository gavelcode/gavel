package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectRepository interface {
	Save(ctx context.Context, project projectagg.Project) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.ProjectID) (projectagg.Project, error)
	FindByKey(ctx context.Context, tenantID tenant.TenantID, key valueobjects.Key) (projectagg.Project, error)
}
