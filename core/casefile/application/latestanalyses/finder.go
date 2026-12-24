package latestanalyses

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	LatestAnalyses(ctx context.Context, tenantID tenant.TenantID, followed []ProjectBranch) (map[string]Analysis, error)
}
