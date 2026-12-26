package services

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
)

type TenantProvisioner interface {
	Provision(ctx context.Context, t tenant.Tenant, admin user.User) error
}
