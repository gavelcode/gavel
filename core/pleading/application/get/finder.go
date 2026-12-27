package get

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.PleadingID) (*PleadingDetail, error)
}

type Verdicts interface {
	VerdictOf(ctx context.Context, tenantID tenant.TenantID, projectID, commitSHA, runBranch string) (*GateResult, error)
}

type ProjectKeys interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error)
}
