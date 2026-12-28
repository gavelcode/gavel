package projectids

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectIDs interface {
	IDOf(ctx context.Context, tenantID tenant.TenantID, key projectvo.Key) (projectvo.ProjectID, error)
}
