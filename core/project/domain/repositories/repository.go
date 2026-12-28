package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectRepository interface {
	Save(ctx context.Context, project aggregates.Project) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.ProjectID) (aggregates.Project, error)
	FindByKey(ctx context.Context, tenantID tenant.TenantID, key valueobjects.Key) (aggregates.Project, error)
}
