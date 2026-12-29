package firstadministrator_test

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
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type scene struct {
	fake        *authenticationtest.FakeMembers
	credentials *memauth.PasswordCredentialRepository
	handler     *firstadministrator.Handler
}

func newScene(t *testing.T) scene {
	t.Helper()
	fake := authenticationtest.NewFakeMembers()
	credentials := memauth.NewPasswordCredentialRepository()
	giver := temporarypassword.NewGiver(fake, credentials, memauth.NewSessionRepository(), memauth.NewFakeHasher())
	return scene{
		fake: fake, credentials: credentials,
		handler: firstadministrator.NewHandler(
			fake, unfinishedmember.NewFinder(fake),
			provisiontenant.NewHandler(fake, unfinishedmember.NewFinder(fake), giver),
			createuser.NewHandler(fake, unfinishedmember.NewFinder(fake), giver)),
	}
}

func (stage scene) command(t *testing.T) firstadministrator.Command {
	t.Helper()
	cmd, err := firstadministrator.NewCommand("default", "Default", "admin@gavel.local", "Administrator", "first-password", testTime)
	require.NoError(t, err)
	return cmd
}

func (stage scene) administrator(t *testing.T) members.Member {
	t.Helper()
	admin, err := stage.fake.BySlugAndEmail(context.Background(), organizationtest.TenantSlug(t, "default"), organizationtest.UserEmail(t, "admin@gavel.local"))
	require.NoError(t, err)
	return admin
}

func (stage scene) emptyOrganization(t *testing.T) tenantvo.TenantID {
	t.Helper()
	return stage.fake.Organization(t, organizationtest.TenantSlug(t, "default"), organizationtest.TenantDisplayName(t, "Default"), testTime)
}

func (stage scene) pending(t *testing.T, tenantID tenantvo.TenantID, email, name string, role uservo.Role) members.Member {
	t.Helper()
	added, err := stage.fake.Add(context.Background(), members.NewMember{
		TenantID: tenantID, Email: organizationtest.UserEmail(t, email), DisplayName: organizationtest.UserDisplayName(t, name),
		Role: role, OccurredAt: testTime,
	})
	require.NoError(t, err)
	return added.Member
}

func TestExecuteProvisionsTheOrganizationWhenThereIsNone(t *testing.T) {
	scene := newScene(t)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.True(t, result.Seeded)
	admin := scene.administrator(t)
	assert.True(t, admin.Admitted)
	assert.Equal(t, uservo.RoleAdmin, admin.Role)
	credential, err := scene.credentials.ByUserID(context.Background(), admin.UserID)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
}

func TestExecuteAddsTheAdministratorToAnOrganizationThatLostEveryone(t *testing.T) {
	scene := newScene(t)
	scene.emptyOrganization(t)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.True(t, result.Seeded)
	assert.True(t, scene.administrator(t).Admitted)
}

func TestExecuteDoesNotBringBackAnAdministratorWhoWasRemovedWhileOthersRemain(t *testing.T) {
	scene := newScene(t)
	tenantID := scene.emptyOrganization(t)
	scene.pending(t, tenantID, "boss@gavel.local", "Boss", uservo.RoleAdmin)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.False(t, result.Seeded)
	_, err = scene.fake.ByTenantAndEmail(context.Background(), tenantID, organizationtest.UserEmail(t, "admin@gavel.local"))
	require.ErrorIs(t, err, members.ErrMemberNotFound)
}

func TestExecuteCompletesAnAdministratorLeftWithoutAPasswordWhateverTheirName(t *testing.T) {
	scene := newScene(t)
	tenantID := scene.emptyOrganization(t)
	scene.pending(t, tenantID, "admin@gavel.local", "Renamed Boss", uservo.RoleAdmin)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.True(t, result.Seeded)
	admin := scene.administrator(t)
	assert.True(t, admin.Admitted)
	assert.Equal(t, "Renamed Boss", admin.DisplayName)
	_, err = scene.credentials.ByUserID(context.Background(), admin.UserID)
	require.NoError(t, err)
}

func TestExecuteLeavesAnUnfinishedAdministratorWhoIsNotOneAlone(t *testing.T) {
	scene := newScene(t)
	tenantID := scene.emptyOrganization(t)
	viewer := scene.pending(t, tenantID, "admin@gavel.local", "Viewer", uservo.RoleViewer)

	result, err := scene.handler.Execute(context.Background(), scene.command(t))

	require.NoError(t, err)
	assert.False(t, result.Seeded)
	_, err = scene.credentials.ByUserID(context.Background(), viewer.UserID)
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
