package getbaseline

import (
	"context"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	Find(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branches ...casefilevo.Branch) (Result, bool, error)
}
