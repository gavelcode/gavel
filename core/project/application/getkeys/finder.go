package getkeys

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]string, error)
}
