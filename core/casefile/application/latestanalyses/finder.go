package latestanalyses

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	LatestAnalyses(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]Analysis, error)
}
