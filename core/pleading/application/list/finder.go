package list

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID, status string, inProjects []string, limit, offset int) ([]PleadingSummary, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]string, error)
}

type Verdicts interface {
	VerdictsOf(ctx context.Context, tenantID tenant.TenantID, commits []ProjectCommit) (map[ProjectCommit]GateResult, error)
}
