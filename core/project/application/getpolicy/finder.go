package getpolicy

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	Policy(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (Result, error)
}
