package latestanalysis

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	OfProjects(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]Analysis, error)
}
