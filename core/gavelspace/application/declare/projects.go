package declare

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Projects interface {
	IDsOf(ctx context.Context, tenantID tenant.TenantID, keys []projectvo.Key) (map[string]projectvo.ProjectID, error)
}
