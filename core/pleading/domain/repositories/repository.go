package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type PleadingRepository interface {
	Save(ctx context.Context, pleading aggregates.Pleading) error
	FindByNumber(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, number valueobjects.Number) (aggregates.Pleading, error)
}
