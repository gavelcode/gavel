package loadgavelspace

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/model/tenant"
	projectmodel "github.com/usegavel/gavel/core/project/domain/model"
	"github.com/usegavel/gavel/core/project/domain/model/archpolicy"
)

type ArchPolicyLoader interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
}

type ProjectSaver interface {
	Save(ctx context.Context, project projectmodel.Project) error
	FindByKey(ctx context.Context, tenantID tenant.TenantID, key string) (projectmodel.Project, error)
}
