package listfindings

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	List(ctx context.Context, tenantID tenant.TenantID, filters Filters, limit, offset int) ([]FindingView, int, error)
}

type GavelspaceProjects interface {
	ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]string, error)
}

type ProjectKeys interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]string, error)
}
