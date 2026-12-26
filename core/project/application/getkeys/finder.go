package getkeys

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) (map[string]string, error)
}
