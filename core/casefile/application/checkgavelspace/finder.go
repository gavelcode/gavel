package checkgavelspace

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Owners interface {
	OwnerOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (string, bool, error)
}

type ProjectKeys interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error)
}

type Checker interface {
	Execute(ctx context.Context, query Query) error
}
