package file

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type JudgedRuns interface {
	JudgedRunOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, commit pleadingvo.Commit, branch pleadingvo.RunBranch) (pleadingvo.JudgedRun, bool, error)
}
