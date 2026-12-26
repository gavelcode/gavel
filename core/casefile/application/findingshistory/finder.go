package findingshistory

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	TotalsByDay(ctx context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, days []time.Time) ([]Day, error)
}
