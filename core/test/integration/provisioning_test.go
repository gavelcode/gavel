package appintegration_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/firstadministrator"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
)

type provisioningFixture struct {
	tenants     *memorg.TenantRepository
	users       *memorg.UserRepository
	credentials *memauth.PasswordCredentialRepository
	provision   *provisiontenant.Handler
	first       *firstadministrator.Handler
}

func newProvisioningFixture() provisioningFixture {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	organization := organizationMembers(tenants, users)
	giver := temporarypassword.NewGiver(organization, credentials, memauth.NewSessionRepository(), memauth.NewFakeHasher())
	provision := provisiontenant.NewHandler(organization, unfinishedmember.NewFinder(organization), giver)
	return provisioningFixture{
		tenants: tenants, users: users, credentials: credentials, provision: provision,
		first: firstadministrator.NewHandler(
			organization, unfinishedmember.NewFinder(organization), provision,
			createuser.NewHandler(organization, unfinishedmember.NewFinder(organization), giver)),
	}
}

func TestProvisioningStoresTheOrganizationAndItsAdministratorWithATemporaryPassword(t *testing.T) {
	fixture := newProvisioningFixture()
	cmd, err := provisiontenant.NewCommand("acme", "Acme Corp", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)

	result, err := fixture.provision.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.NotEmpty(t, result.TenantID)
	assert.NotEmpty(t, result.AdminUserID)
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	savedTenant, err := fixture.tenants.BySlug(context.Background(), slug)
	require.NoError(t, err)
	assert.True(t, savedTenant.Status().IsActive())
	email, err := uservo.NewEmail("admin@acme.com")
	require.NoError(t, err)
	admin, err := fixture.users.ByEmail(context.Background(), savedTenant.ID(), email)
	require.NoError(t, err)
	assert.Equal(t, uservo.RoleAdmin, admin.Role())
	credential, err := fixture.credentials.ByUserID(context.Background(), admin.ID())
	require.NoError(t, err)
	assert.True(t, credential.MustChange(), "the provisioned admin must rotate its password on first login")
}

func TestProvisioningSaysThatTheOrganizationAndItsAdministratorWereCreatedAndGotAPassword(t *testing.T) {
	fixture := newProvisioningFixture()
	cmd, err := provisiontenant.NewCommand("acme", "Acme Corp", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)

	result, err := fixture.provision.Execute(context.Background(), cmd)

	require.NoError(t, err)
	names := make([]string, 0, len(result.Events))
	for _, each := range result.Events {
		names = append(names, each.Name)
	}
	assert.Equal(t, []string{tenantagg.EventNameTenantCreated, useragg.EventNameUserCreated, passwordcredential.EventNamePasswordSet, useragg.EventNameUserActivated}, names)
}

func TestFirstAdministratorDoesNotWriteACompleteAdministratorAgain(t *testing.T) {
	fixture := newProvisioningFixture()
	cmd, err := firstadministrator.NewCommand("default", "Default", "admin@gavel.local", "Administrator", "first-password", testTime)
	require.NoError(t, err)
	_, err = fixture.first.Execute(context.Background(), cmd)
	require.NoError(t, err)
	slug, err := tenantvo.NewSlug("default")
	require.NoError(t, err)
	email, err := uservo.NewEmail("admin@gavel.local")
	require.NoError(t, err)
	home, err := fixture.tenants.BySlug(context.Background(), slug)
	require.NoError(t, err)
	before, err := fixture.users.ByEmail(context.Background(), home.ID(), email)
	require.NoError(t, err)

	result, err := fixture.first.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.False(t, result.Seeded)
	after, err := fixture.users.ByEmail(context.Background(), home.ID(), email)
	require.NoError(t, err)
	assert.Equal(t, before.Version(), after.Version())
}

func TestCreateUserSaysThatThePersonWasCreatedAndGotAPassword(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	tenantID := mustCreateTenant(t, fixture)
	cmd, err := createuser.NewCommand(tenantID, "alice@example.com", "Alice", "admin", "hunter22", testTime)
	require.NoError(t, err)

	result, err := fixture.createUser.Execute(context.Background(), cmd)

	require.NoError(t, err)
	names := make([]string, 0, len(result.Events))
	for _, each := range result.Events {
		names = append(names, each.Name)
	}
	assert.Equal(t, []string{useragg.EventNameUserCreated, passwordcredential.EventNamePasswordSet, useragg.EventNameUserActivated}, names)
}

func TestCreateUserRefusesAnEmailThatTheOrganizationAlreadyHolds(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	tenantID := mustCreateTenant(t, fixture)
	cmd, err := createuser.NewCommand(tenantID, "alice@example.com", "Alice", "admin", "hunter22", testTime)
	require.NoError(t, err)
	_, err = fixture.createUser.Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = fixture.createUser.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, members.ErrEmailTaken)
	require.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
}

func TestSetPasswordGivingACredentialToAMemberWithoutOneSaysThatThePersonWasActivated(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	sessions := memauth.NewSessionRepository()
	tokens := memauth.NewAPITokenRepository()
	organization := organizationMembers(tenants, users)
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	name, err := tenantvo.NewDisplayName("Acme")
	require.NoError(t, err)
	founder, err := uservo.NewEmail("admin@acme.com")
	require.NoError(t, err)
	founderName, err := uservo.NewDisplayName("Administrator")
	require.NoError(t, err)
	created, err := organization.Provision(context.Background(), members.NewOrganization{
		Slug: slug, DisplayName: name, AdminEmail: founder, AdminDisplayName: founderName, OccurredAt: testTime,
	})
	require.NoError(t, err)
	email, err := uservo.NewEmail("other@acme.com")
	require.NoError(t, err)
	otherName, err := uservo.NewDisplayName("Other")
	require.NoError(t, err)
	_, err = organization.Add(context.Background(), members.NewMember{
		TenantID: created.TenantID, Email: email, DisplayName: otherName, Role: uservo.RoleViewer, OccurredAt: testTime,
	})
	require.NoError(t, err)
	handler := setpassword.NewHandler(organization, credentials, sessions, memauth.NewFakeHasher(), tokens, memauth.NewAPITokenFinder(tokens), memauth.NewPasswordOriginFinder(credentials))
	cmd, err := setpassword.NewCommand("acme", "other@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, result.Events, 2)
	assert.Equal(t, passwordcredential.EventNamePasswordSet, result.Events[0].Name)
	assert.Equal(t, useragg.EventNameUserActivated, result.Events[1].Name)
}
