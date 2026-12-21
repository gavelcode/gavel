package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectRepository interface {
	Save(ctx context.Context, project aggregates.Project) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.ProjectID) (aggregates.Project, error)
	FindByName(ctx context.Context, tenantID tenant.TenantID, name string) (aggregates.Project, error)
	FindByKey(ctx context.Context, tenantID tenant.TenantID, key string) (aggregates.Project, error)
}
