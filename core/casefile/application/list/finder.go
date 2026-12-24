package list

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, inProjects []string, limit, offset int) ([]CaseFileSummary, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]string, error)
}
