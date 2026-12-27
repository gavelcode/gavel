package list

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, inProjects []projectvo.ProjectID, limit, offset int) ([]PleadingSummary, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error)
}

type Verdicts interface {
	VerdictsOf(ctx context.Context, tenantID tenant.TenantID, commits []ProjectCommit) (map[ProjectCommit]GateResult, error)
}

type ProjectKeys interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error)
}
