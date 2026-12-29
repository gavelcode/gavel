package provisiontenant_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type setup struct {
	tenants      *memorg.TenantRepository
	users        *memorg.UserRepository
	credentials  *memauth.PasswordCredentialRepository
	organization members.Members
}

func newSetup() *setup {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	return &setup{
		tenants: tenants, users: users, credentials: memauth.NewPasswordCredentialRepository(),
		organization: authenticationtest.Members(tenants, users),
	}
}

func (s *setup) handler(credentials *failingCredentials) *provisiontenant.Handler {
	credentials.PasswordCredentialRepository = s.credentials
	giver := temporarypassword.NewGiver(s.organization, credentials, memauth.NewSessionRepository(), memauth.NewFakeHasher())
	return provisiontenant.NewHandler(s.organization, unfinishedmember.NewFinder(s.organization), giver)
}

func TestExecuteProvisionsTenantWithAdminAndItsCredential(t *testing.T) {
	world := newSetup()
	cmd, err := provisiontenant.NewCommand("acme", "Acme Corp", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)

	result, err := world.handler(&failingCredentials{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.NotEmpty(t, result.TenantID)
	assert.NotEmpty(t, result.AdminUserID)
	slug := organizationtest.TenantSlug(t, "acme")
	savedTenant, err := world.tenants.BySlug(context.Background(), slug)
	require.NoError(t, err)
	assert.True(t, savedTenant.Status().IsActive())
	email := organizationtest.UserEmail(t, "admin@acme.com")
	admin, err := world.users.ByEmail(context.Background(), savedTenant.ID(), email)
	require.NoError(t, err)
	assert.Equal(t, uservo.RoleAdmin, admin.Role())
	credential, err := world.credentials.ByUserID(context.Background(), admin.ID())
	require.NoError(t, err)
	assert.True(t, credential.MustChange(), "the provisioned admin must rotate its password on first login")
}

func TestExecuteSaysThatTheOrganizationAndItsAdministratorWereCreatedAndGotAPassword(t *testing.T) {
	world := newSetup()
	cmd, err := provisiontenant.NewCommand("acme", "Acme Corp", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)

	result, err := world.handler(&failingCredentials{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	names := make([]string, 0, len(result.Events))
	for _, each := range result.Events {
		names = append(names, each.Name)
	}
	assert.Equal(t, []string{tenantagg.EventNameTenantCreated, useragg.EventNameUserCreated, passwordcredential.EventNamePasswordSet, useragg.EventNameUserActivated}, names)
}

func TestExecuteRejectsDuplicateSlug(t *testing.T) {
	world := newSetup()
	first, err := provisiontenant.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	_, err = world.handler(&failingCredentials{}).Execute(context.Background(), first)
	require.NoError(t, err)

	second, err := provisiontenant.NewCommand("acme", "Acme Two", "other@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	_, err = world.handler(&failingCredentials{}).Execute(context.Background(), second)

	require.ErrorIs(t, err, members.ErrSlugTaken)
}

func TestExecuteRefusesToRepeatAProvisionThatIsComplete(t *testing.T) {
	world := newSetup()
	cmd, err := provisiontenant.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	_, err = world.handler(&failingCredentials{}).Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = world.handler(&failingCredentials{}).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, members.ErrSlugTaken)
}

func TestExecuteGivesACredentialToTheAdministratorLeftWithoutOne(t *testing.T) {
	world := newSetup()
	cmd, err := provisiontenant.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	failing := &failingCredentials{failures: 1}
	handler := world.handler(failing)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err, "the credential could not be stored")

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err, "repeating the request completes it")
	slug := organizationtest.TenantSlug(t, "acme")
	savedTenant, err := world.tenants.BySlug(context.Background(), slug)
	require.NoError(t, err)
	assert.Equal(t, savedTenant.ID().String(), result.TenantID)
	uid, err := uservo.ParseUserID(result.AdminUserID)
	require.NoError(t, err)
	_, err = world.credentials.ByUserID(context.Background(), uid)
	require.NoError(t, err)
}

func TestExecuteDoesNotCompleteAnotherAdministratorOfATakenSlug(t *testing.T) {
	world := newSetup()
	cmd, err := provisiontenant.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	failing := &failingCredentials{failures: 1}
	handler := world.handler(failing)
	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)

	other, err := provisiontenant.NewCommand("acme", "Acme", "other@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), other)

	require.ErrorIs(t, err, members.ErrSlugTaken)
}

func TestExecuteRejectsInvalidSlugAndEmail(t *testing.T) {
	world := newSetup()
	badSlug, err := provisiontenant.NewCommand("ACME corp!", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	_, err = world.handler(&failingCredentials{}).Execute(context.Background(), badSlug)
	require.ErrorIs(t, err, tenantvo.ErrInvalidTenant)

	badEmail, err := provisiontenant.NewCommand("acme", "Acme", "not-an-email", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	_, err = world.handler(&failingCredentials{}).Execute(context.Background(), badEmail)
	require.ErrorIs(t, err, uservo.ErrInvalidEmail)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name                                               string
		slug, displayName, email, adminName, adminPassword string
		at                                                 time.Time
	}{
		{name: "empty slug", displayName: "Acme", email: "a@b.com", adminName: "Admin", adminPassword: "password1", at: testTime},
		{name: "empty display name", slug: "acme", email: "a@b.com", adminName: "Admin", adminPassword: "password1", at: testTime},
		{name: "empty admin email", slug: "acme", displayName: "Acme", adminName: "Admin", adminPassword: "password1", at: testTime},
		{name: "empty admin name", slug: "acme", displayName: "Acme", email: "a@b.com", adminPassword: "password1", at: testTime},
		{name: "empty admin password", slug: "acme", displayName: "Acme", email: "a@b.com", adminName: "Admin", at: testTime},
		{name: "short admin password", slug: "acme", displayName: "Acme", email: "a@b.com", adminName: "Admin", adminPassword: "short", at: testTime},
		{name: "zero time", slug: "acme", displayName: "Acme", email: "a@b.com", adminName: "Admin", adminPassword: "password1", at: time.Time{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := provisiontenant.NewCommand(tc.slug, tc.displayName, tc.email, tc.adminName, tc.adminPassword, tc.at)
			require.ErrorIs(t, err, provisiontenant.ErrInvalidCommand)
		})
	}
	_, err := provisiontenant.NewCommand("acme", "Acme", "a@b.com", "Admin", "short", testTime)
	require.ErrorIs(t, err, password.ErrInvalid)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	world := newSetup()
	finder := unfinishedmember.NewFinder(world.organization)
	giver := temporarypassword.NewGiver(world.organization, world.credentials, memauth.NewSessionRepository(), memauth.NewFakeHasher())
	assert.Panics(t, func() { provisiontenant.NewHandler(nil, finder, giver) })
	assert.Panics(t, func() { provisiontenant.NewHandler(world.organization, nil, giver) })
	assert.Panics(t, func() { provisiontenant.NewHandler(world.organization, finder, nil) })
}

type failingCredentials struct {
	*memauth.PasswordCredentialRepository
	failures int
}

func (f *failingCredentials) Save(ctx context.Context, credential passwordcredential.PasswordCredential) error {
	if f.failures > 0 {
		f.failures--
		return errors.New("database went away")
	}
	if err := f.PasswordCredentialRepository.Save(ctx, credential); err != nil {
		return fmt.Errorf("save the credential: %w", err)
	}
	return nil
}

func TestExecuteDoesNotMakeAnAdministratorOfAMemberWhoIsNotOne(t *testing.T) {
	world := newSetup()
	first, err := provisiontenant.NewCommand("acme", "Acme", "owner@acme.com", "Owner", "s3cret-pass", testTime)
	require.NoError(t, err)
	handler := world.handler(&failingCredentials{})
	_, err = handler.Execute(context.Background(), first)
	require.NoError(t, err)
	savedTenant, err := world.tenants.BySlug(context.Background(), organizationtest.TenantSlug(t, "acme"))
	require.NoError(t, err)
	viewer, err := useragg.NewUser(savedTenant.ID(), organizationtest.UserEmail(t, "admin@acme.com"),
		organizationtest.UserDisplayName(t, "Viewer"), uservo.RoleViewer, testTime)
	require.NoError(t, err)
	viewer.ClearEvents()
	require.NoError(t, world.users.Save(context.Background(), viewer))
	repeat, err := provisiontenant.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), repeat)

	require.ErrorIs(t, err, members.ErrSlugTaken)
	_, err = world.credentials.ByUserID(context.Background(), viewer.ID())
	require.ErrorIs(t, err, passwordcredential.ErrNotFound)
}

func TestExecuteRefusesToCompleteAnOrganizationUnderAnotherDisplayNameSayingTheStoredOne(t *testing.T) {
	world := newSetup()
	cmd, err := provisiontenant.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)
	handler := world.handler(&failingCredentials{failures: 1})
	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	other, err := provisiontenant.NewCommand("acme", "Acme Holdings", "admin@acme.com", "Administrator", "s3cret-pass", testTime)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), other)

	require.ErrorIs(t, err, provisiontenant.ErrOrganizationNamed)
	assert.Contains(t, err.Error(), "exists without the password of its administrator")
	assert.Contains(t, err.Error(), "named Acme:")
	savedTenant, err := world.tenants.BySlug(context.Background(), organizationtest.TenantSlug(t, "acme"))
	require.NoError(t, err)
	assert.Equal(t, "Acme", savedTenant.DisplayName())
}
