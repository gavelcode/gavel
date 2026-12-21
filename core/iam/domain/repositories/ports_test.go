package repositories_test

import (
	"context"
	"testing"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/session"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	"github.com/usegavel/gavel/core/iam/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/session"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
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

type fakeSessionRepo struct{}

func (fakeSessionRepo) Save(context.Context, session.Session) error { return nil }
func (fakeSessionRepo) ByTokenHash(context.Context, sessionvo.TokenHash) (session.Session, error) {
	return session.Session{}, nil
}
func (fakeSessionRepo) DeleteAllForUser(context.Context, uservo.UserID) error   { return nil }
func (fakeSessionRepo) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }

type fakeAPITokenRepo struct{}

func (fakeAPITokenRepo) Save(context.Context, apitoken.APIToken) error { return nil }
func (fakeAPITokenRepo) ByID(context.Context, apitokenvo.APITokenID) (apitoken.APIToken, error) {
	return apitoken.APIToken{}, nil
}
func (fakeAPITokenRepo) ByTokenHash(context.Context, apitokenvo.SecretHash) (apitoken.APIToken, error) {
	return apitoken.APIToken{}, nil
}
func (fakeAPITokenRepo) ListByUser(context.Context, uservo.UserID) ([]apitoken.APIToken, error) {
	return nil, nil
}

func TestPortsAreSatisfiedByImplementations(t *testing.T) {
	var _ repositories.TenantRepository = fakeTenantRepo{}
	var _ repositories.UserRepository = fakeUserRepo{}
	var _ repositories.SessionRepository = fakeSessionRepo{}
	var _ repositories.APITokenRepository = fakeAPITokenRepo{}
}
