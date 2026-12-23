package get

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, id string) (*PleadingDetail, error)
}

type Verdicts interface {
	VerdictOf(ctx context.Context, tenantID tenant.TenantID, projectID, commitSHA string) (*GateResult, error)
}
