package get

import (
	"context"

	"github.com/usegavel/gavel/core/domain/iam/model/tenant"
	"github.com/usegavel/gavel/core/project/application/projectview"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, id string) (*projectview.ProjectDetail, error)
}
