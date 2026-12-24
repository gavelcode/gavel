package list

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, inProjects []projectvo.ProjectID, limit, offset int) ([]CaseFileSummary, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error)
}
