package loadgavelspace

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/archpolicy"
)

type ArchPolicyLoader interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
}

type ProjectSaver interface {
	Save(ctx context.Context, project aggregates.Project) error
	FindByKey(ctx context.Context, tenantID tenant.TenantID, key string) (aggregates.Project, error)
}
