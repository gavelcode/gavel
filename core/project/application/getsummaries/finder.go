package getsummaries

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/list"
)

type Finder interface {
	SummariesOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) ([]list.ProjectSummary, error)
}
