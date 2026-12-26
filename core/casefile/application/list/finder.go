package list

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	List(ctx context.Context, tenantID tenant.TenantID, filters Filters, limit, offset int) ([]CaseFileSummary, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error)
}
