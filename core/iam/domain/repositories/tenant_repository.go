package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type TenantRepository interface {
	Save(ctx context.Context, t tenant.Tenant) error
	ByID(ctx context.Context, id tenantvo.TenantID) (tenant.Tenant, error)
	BySlug(ctx context.Context, slug tenantvo.Slug) (tenant.Tenant, error)
}
