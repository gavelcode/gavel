package latestanalysis

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	OfProjects(ctx context.Context, tenantID tenant.TenantID, followed []Followed) (map[string]Analysis, error)
}
