package get

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	GetByName(ctx context.Context, tenantID tenant.TenantID, name string) (*GavelspaceDetail, error)
}
