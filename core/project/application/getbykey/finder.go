package getbykey

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	GetByKey(ctx context.Context, tenantID tenant.TenantID, key string) (*ProjectDetail, error)
}
