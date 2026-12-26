package getsummaries

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	SummariesOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]list.ProjectSummary, error)
}
