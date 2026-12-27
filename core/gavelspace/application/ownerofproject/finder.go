package ownerofproject

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	OwnerOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (string, bool, error)
}
