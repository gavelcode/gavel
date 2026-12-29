package getfollowedbranches

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Followed struct {
	ProjectID valueobjects.ProjectID
	Branch    string
	Former    []string
}

type Finder interface {
	FollowedBranchesOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]Followed, error)
}
