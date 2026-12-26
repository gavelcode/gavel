package services

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
)

type TenantProvisioner interface {
	Provision(ctx context.Context, t tenant.Tenant, admin user.User) error
}
