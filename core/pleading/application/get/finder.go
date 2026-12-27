package get

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.PleadingID) (*PleadingDetail, error)
}

type Verdicts interface {
	VerdictOf(ctx context.Context, tenantID tenant.TenantID, projectID, commitSHA, branch string) (*GateResult, error)
}
