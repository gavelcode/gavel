package searchfindings

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	Find(ctx context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, text string, limit int) ([]Match, error)
}
