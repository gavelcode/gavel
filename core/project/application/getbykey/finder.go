package getbykey

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/projectview"
)

type Finder interface {
	GetByKey(ctx context.Context, tenantID tenant.TenantID, key string) (*projectview.ProjectDetail, error)
}
