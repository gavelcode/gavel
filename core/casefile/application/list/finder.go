package list

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID string, inProjects []string, limit, offset int) ([]CaseFileSummary, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]string, error)
}
