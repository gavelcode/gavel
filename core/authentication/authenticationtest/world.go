package authenticationtest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

const MemberPassword = "hunter22"

type World struct {
	Tenants     *memorg.TenantRepository
	Users       *memorg.UserRepository
	Credentials *memauth.PasswordCredentialRepository
	Hasher      *memauth.FakeHasher
	Members     members.Members
	Tenant      tenant.Tenant
	At          time.Time
}

func NewWorld(tb testing.TB, at time.Time) World {
	tb.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(tb, err)
	home, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(tb, "Acme"), at)
	require.NoError(tb, err)
	home.ClearEvents()
	require.NoError(tb, tenants.Save(context.Background(), home))
	home, err = tenants.ByID(context.Background(), home.ID())
	require.NoError(tb, err)
	return World{
		Tenants: tenants, Users: users, Credentials: memauth.NewPasswordCredentialRepository(),
		Hasher: memauth.NewFakeHasher(), Members: Members(tenants, users), Tenant: home, At: at,
	}
}

func (w World) Member(tb testing.TB, email string, role uservo.Role, mustChange bool) user.User {
	tb.Helper()
	address, err := uservo.NewEmail(email)
	require.NoError(tb, err)
	created, err := user.NewUser(w.Tenant.ID(), address, organizationtest.UserDisplayName(tb, "Alice"), role, w.At)
	require.NoError(tb, err)
	created.ClearEvents()
	require.NoError(tb, w.Users.Save(context.Background(), created))
	stored, err := w.Users.ByID(context.Background(), created.ID())
	require.NoError(tb, err)
	Credential(tb, w.Credentials, w.Hasher, stored.ID(), MemberPassword, mustChange, w.At)
	return stored
}

func (w World) Suspend(tb testing.TB) {
	tb.Helper()
	current, err := w.Tenants.ByID(context.Background(), w.Tenant.ID())
	require.NoError(tb, err)
	require.NoError(tb, current.Suspend(w.At.Add(time.Minute)))
	current.ClearEvents()
	require.NoError(tb, w.Tenants.Save(context.Background(), current))
}

func (w World) Deactivate(tb testing.TB, member user.User) {
	tb.Helper()
	current, err := w.Users.ByID(context.Background(), member.ID())
	require.NoError(tb, err)
	require.NoError(tb, current.Deactivate(w.At.Add(time.Minute)))
	current.ClearEvents()
	require.NoError(tb, w.Users.Save(context.Background(), current))
}
