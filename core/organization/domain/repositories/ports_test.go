package repositories_test

import (
	"context"
	"testing"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type fakeTenantRepo struct{}

func (fakeTenantRepo) Save(context.Context, tenant.Tenant) error { return nil }
func (fakeTenantRepo) ByID(context.Context, tenantvo.TenantID) (tenant.Tenant, error) {
	return tenant.Tenant{}, nil
}
func (fakeTenantRepo) BySlug(context.Context, tenantvo.Slug) (tenant.Tenant, error) {
	return tenant.Tenant{}, nil
}

type fakeUserRepo struct{}

func (fakeUserRepo) Save(context.Context, user.User) error                  { return nil }
func (fakeUserRepo) ByID(context.Context, uservo.UserID) (user.User, error) { return user.User{}, nil }
func (fakeUserRepo) ByEmail(context.Context, tenantvo.TenantID, uservo.Email) (user.User, error) {
	return user.User{}, nil
}
func (fakeUserRepo) CountByTenant(context.Context, tenantvo.TenantID) (int, error) { return 0, nil }
func (fakeUserRepo) ChangeMember(context.Context, tenantvo.TenantID, uservo.UserID, func(*user.User, uservo.OtherAdministrators) error) error {
	return nil
}

func TestPortsAreSatisfiedByImplementations(t *testing.T) {
	var _ repositories.TenantRepository = fakeTenantRepo{}
	var _ repositories.UserRepository = fakeUserRepo{}
}
