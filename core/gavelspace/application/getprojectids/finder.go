package getprojectids

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]string, error)
}
