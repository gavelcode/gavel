package get

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/projectview"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, id string) (*projectview.ProjectDetail, error)
}
