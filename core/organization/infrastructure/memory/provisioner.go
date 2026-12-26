package memory

import (
	"context"

	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/services"
)

type Provisioner struct {
	tenants *TenantRepository
	users   *UserRepository
}

var _ services.TenantProvisioner = (*Provisioner)(nil)

func NewProvisioner(tenants *TenantRepository, users *UserRepository) *Provisioner {
	return &Provisioner{tenants: tenants, users: users}
}

func (p *Provisioner) Provision(ctx context.Context, tenant tenantagg.Tenant, admin useragg.User) error {
	if err := p.tenants.Save(ctx, tenant); err != nil {
		return err
	}
	if err := p.users.Save(ctx, admin); err != nil {
		p.tenants.remove(tenant.ID())
		return err
	}
	return nil
}
