package latestverdicts

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	LatestVerdicts(ctx context.Context, tenantID tenant.TenantID, commits []ProjectCommit, withRulings bool) (map[ProjectCommit]Verdict, error)
}
