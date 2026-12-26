package services

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type JudgingPolicies interface {
	ForProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (judgingpolicy.Policy, error)
}
