package registerproject

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Projects interface {
	Exists(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (bool, error)
}
