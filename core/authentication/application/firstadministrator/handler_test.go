package firstadministrator_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/firstadministrator"
	"github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type scene struct {
	tenants     *memorg.TenantRepository
	users       *memorg.UserRepository
	credentials *memauth.PasswordCredentialRepository
	handler     *firstadministrator.Handler
}

func newScene(t *testing.T) scene {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	organization := authenticationtest.Members(tenants, users)
	giver := temporarypassword.NewGiver(organization, credentials, memauth.NewSessionRepository(), memauth.NewFakeHasher())
	return scene{
		tenants: tenants, users: users, credentials: credentials,
		handler: firstadministrator.NewHandler(
			organization, unfinishedmember.NewFinder(organization),
			provisiontenant.NewHandler(organization, unfinishedmember.NewFinder(organization), giver),
			createuser.NewHandler(organization, unfinishedmember.NewFinder(organization), giver)),
	}
}

func (stage scene) command(t *testing.T) firstadministrator.Command {
	t.Helper()
	cmd, err := firstadministrator.NewCommand("default", "Default", "admin@gavel.local", "Administrator", "first-password", testTime)
	require.NoError(t, err)
	return cmd
}

func (stage scene) administrator(t *testing.T) user.User {
	t.Helper()
	home, err := stage.tenants.BySlug(context.Background(), organizationtest.TenantSlug(t, "default"))
	require.NoError(t, err)
	admin, err := stage.users.ByEmail(context.Background(), home.ID(), organizationtest.UserEmail(t, "admin@gavel.local"))
	require.NoError(t, err)
	return admin
}

func TestExecuteProvisionsTheOrganizationWhenThereIsNone(t *testing.T) {
	scene := newScene(t)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.True(t, result.Seeded)
	admin := scene.administrator(t)
	assert.True(t, admin.IsActive())
	assert.Equal(t, uservo.RoleAdmin, admin.Role())
	credential, err := scene.credentials.ByUserID(context.Background(), admin.ID())
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
}

func TestExecuteDoesNothingWhenTheAdministratorIsComplete(t *testing.T) {
	scene := newScene(t)
	_, err := scene.handler.Execute(context.Background(), scene.command(t))
	require.NoError(t, err)
	before := scene.administrator(t)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.False(t, result.Seeded)
	after := scene.administrator(t)
	assert.Equal(t, before.Version(), after.Version())
}

func TestExecuteAddsTheAdministratorToAnOrganizationThatLostEveryone(t *testing.T) {
	scene := newScene(t)
	home, err := tenant.NewTenant(organizationtest.TenantSlug(t, "default"), organizationtest.TenantDisplayName(t, "Default"), testTime)
	require.NoError(t, err)
	require.NoError(t, scene.tenants.Save(context.Background(), home))

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.True(t, result.Seeded)
	admin := scene.administrator(t)
	assert.True(t, admin.IsActive())
}

func TestExecuteDoesNotBringBackAnAdministratorWhoWasRemovedWhileOthersRemain(t *testing.T) {
	scene := newScene(t)
	home, err := tenant.NewTenant(organizationtest.TenantSlug(t, "default"), organizationtest.TenantDisplayName(t, "Default"), testTime)
	require.NoError(t, err)
	require.NoError(t, scene.tenants.Save(context.Background(), home))
	other, err := user.NewUser(home.ID(), organizationtest.UserEmail(t, "boss@gavel.local"), organizationtest.UserDisplayName(t, "Boss"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	require.NoError(t, scene.users.Save(context.Background(), other))

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.False(t, result.Seeded)
	_, err = scene.users.ByEmail(context.Background(), home.ID(), organizationtest.UserEmail(t, "admin@gavel.local"))
	require.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestExecuteCompletesAnAdministratorLeftWithoutAPasswordWhateverTheirName(t *testing.T) {
	scene := newScene(t)
	home, err := tenant.NewTenant(organizationtest.TenantSlug(t, "default"), organizationtest.TenantDisplayName(t, "Default"), testTime)
	require.NoError(t, err)
	require.NoError(t, scene.tenants.Save(context.Background(), home))
	half, err := user.NewPendingUser(home.ID(), organizationtest.UserEmail(t, "admin@gavel.local"), organizationtest.UserDisplayName(t, "Renamed Boss"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	require.NoError(t, scene.users.Save(context.Background(), half))

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.True(t, result.Seeded)
	admin := scene.administrator(t)
	assert.True(t, admin.IsActive())
	assert.Equal(t, "Renamed Boss", admin.DisplayName())
	_, err = scene.credentials.ByUserID(context.Background(), admin.ID())
	require.NoError(t, err)
}

func TestExecuteLeavesAnUnfinishedAdministratorWhoIsNotOneAlone(t *testing.T) {
	scene := newScene(t)
	home, err := tenant.NewTenant(organizationtest.TenantSlug(t, "default"), organizationtest.TenantDisplayName(t, "Default"), testTime)
	require.NoError(t, err)
	require.NoError(t, scene.tenants.Save(context.Background(), home))
	viewer, err := user.NewPendingUser(home.ID(), organizationtest.UserEmail(t, "admin@gavel.local"), organizationtest.UserDisplayName(t, "Viewer"), uservo.RoleViewer, testTime)
	require.NoError(t, err)
	require.NoError(t, scene.users.Save(context.Background(), viewer))

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.False(t, result.Seeded)
	_, err = scene.credentials.ByUserID(context.Background(), viewer.ID())
	require.ErrorIs(t, err, passwordcredential.ErrNotFound)
}

func TestExecuteRefusesAPasswordThatBreaksTheRuleOnlyWhenItHasToSeed(t *testing.T) {
	scene := newScene(t)
	_, err := scene.handler.Execute(context.Background(), scene.command(t))
	require.NoError(t, err)
	short, err := firstadministrator.NewCommand("default", "Default", "admin@gavel.local", "Administrator", "short", testTime)
	require.NoError(t, err)

	result, err := scene.handler.Execute(context.Background(), short)
	require.NoError(t, err)
	assert.False(t, result.Seeded)

	fresh := newScene(t)
	_, err = fresh.handler.Execute(context.Background(), short)
	require.ErrorIs(t, err, provisiontenant.ErrInvalidCommand)
}

func TestNewCommandRefusesWhatIsMissing(t *testing.T) {
	_, err := firstadministrator.NewCommand("", "Default", "admin@gavel.local", "Administrator", "first-password", testTime)
	require.ErrorIs(t, err, firstadministrator.ErrInvalidCommand)
	_, err = firstadministrator.NewCommand("default", "Default", "admin@gavel.local", "Administrator", "first-password", time.Time{})
	require.ErrorIs(t, err, firstadministrator.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	assert.Panics(t, func() { firstadministrator.NewHandler(nil, nil, nil, nil) })
}
