package resetpassword_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/resetpassword"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/application/apperr"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

const (
	validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	temporary    = "Temporary-1"
)

type office struct {
	world    authenticationtest.World
	sessions *memauth.SessionRepository
	admin    authenticationtest.Person
	member   authenticationtest.Person
	handler  *resetpassword.Handler
}

func newOffice(t *testing.T) *office {
	t.Helper()
	world := authenticationtest.NewWorld(t, testTime)
	sessions := memauth.NewSessionRepository()
	return &office{
		world:    world,
		sessions: sessions,
		admin:    world.Member(t, "admin@acme.com", uservo.RoleAdmin, false),
		member:   world.Member(t, "member@acme.com", uservo.RoleViewer, false),
		handler:  resetpassword.NewHandler(world.Members, world.Credentials, world.Hasher),
	}
}

func (o *office) command(t *testing.T, tenantID tenant.TenantID, target uservo.UserID, actor authenticationtest.Person, plain string) resetpassword.Command {
	t.Helper()
	cmd, err := resetpassword.NewCommand(tenantID.String(), target.String(), actor.ID().String(), plain, uservo.RoleAdmin.Permissions().Strings(), testTime.Add(time.Hour))
	require.NoError(t, err)
	return cmd
}

func (o *office) openSession(t *testing.T, owner authenticationtest.Person) session.Session {
	t.Helper()
	opened := authenticationtest.NewSession(t, validSession, owner.ID(), testTime, testTime.Add(24*time.Hour))
	opened.ClearEvents()
	require.NoError(t, o.sessions.Save(context.Background(), opened))
	return opened
}

func TestExecuteGivesAPersonOfTheOrganizationATemporaryPasswordThatMustBeChanged(t *testing.T) {
	office := newOffice(t)

	result, err := office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member.ID(), office.admin, temporary))

	require.NoError(t, err)
	assert.Equal(t, office.member.ID().String(), result.UserID)
	credential, err := office.world.Credentials.ByUserID(context.Background(), office.member.ID())
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	assert.True(t, testTime.Add(time.Hour).Equal(credential.ChangedAt()))
	right, err := office.world.Hasher.Verify(context.Background(), temporary, credential.Hash())
	require.NoError(t, err)
	assert.True(t, right)
	require.Len(t, result.Events, 1)
	assert.Equal(t, passwordcredential.EventNamePasswordReplaced, result.Events[0].Name)
}

func TestExecuteLeavesTheSessionsOfThePersonRefusedByTheNewPassword(t *testing.T) {
	office := newOffice(t)
	opened := office.openSession(t, office.member)
	before, err := office.world.Credentials.ByUserID(context.Background(), office.member.ID())
	require.NoError(t, err)
	require.Equal(t, services.Admitted, services.AdmitSession(true, office.member.ActiveSince(), before, opened, testTime.Add(time.Minute)))

	_, err = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member.ID(), office.admin, temporary))

	require.NoError(t, err)
	after, err := office.world.Credentials.ByUserID(context.Background(), office.member.ID())
	require.NoError(t, err)
	assert.Equal(t, services.Refused, services.AdmitSession(true, office.member.ActiveSince(), after, opened, testTime.Add(2*time.Hour)))
}

func TestExecuteGivesAMemberWithoutACredentialOne(t *testing.T) {
	office := newOffice(t)
	bare, err := office.world.Members.Add(context.Background(), members.NewMember{
		TenantID: office.world.Tenant.ID(), Email: organizationtest.UserEmail(t, "bare@acme.com"),
		DisplayName: organizationtest.UserDisplayName(t, "Bare"), Role: uservo.RoleViewer, OccurredAt: testTime,
	})
	require.NoError(t, err)

	_, err = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), bare.Member.UserID, office.admin, temporary))

	require.NoError(t, err)
	credential, err := office.world.Credentials.ByUserID(context.Background(), bare.Member.UserID)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
}

func TestExecuteRefusesToGiveYourselfATemporaryPassword(t *testing.T) {
	office := newOffice(t)

	_, err := office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.admin.ID(), office.admin, temporary))

	require.ErrorIs(t, err, resetpassword.ErrOwnPassword)
	assert.Contains(t, err.Error(), "asks for the current password")
	credential, err := office.world.Credentials.ByUserID(context.Background(), office.admin.ID())
	require.NoError(t, err)
	assert.False(t, credential.MustChange())
	assert.True(t, testTime.Equal(credential.ChangedAt()))
}

func TestExecuteDoesNotFindWhoBelongsToAnotherOrganizationOrNoOne(t *testing.T) {
	office := newOffice(t)
	elsewhere, err := office.world.Members.Provision(context.Background(), members.NewOrganization{
		Slug: organizationtest.TenantSlug(t, "elsewhere"), DisplayName: organizationtest.TenantDisplayName(t, "Elsewhere"),
		AdminEmail: organizationtest.UserEmail(t, "stranger@other.com"), AdminDisplayName: organizationtest.UserDisplayName(t, "Stranger"),
		OccurredAt: testTime,
	})
	require.NoError(t, err)
	stranger := elsewhere.Admin
	authenticationtest.Credential(t, office.world.Credentials, office.world.Hasher, stranger.UserID, "TheirOwnPass1", false, testTime)
	ghost := uservo.NewUserID(uuid.New())

	for _, target := range []uservo.UserID{stranger.UserID, ghost} {
		_, err = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), target, office.admin, temporary))
		require.ErrorIs(t, err, members.ErrMemberNotFound)
	}
	credential, err := office.world.Credentials.ByUserID(context.Background(), stranger.UserID)
	require.NoError(t, err)
	assert.False(t, credential.MustChange())
}

func TestTwoAdministratorsGivingAPasswordAtOnceLeaveOneUsablePassword(t *testing.T) {
	office := newOffice(t)

	var group sync.WaitGroup
	results := make([]error, 2)
	for index, plain := range []string{"Temporary-A", "Temporary-B"} {
		group.Add(1)
		go func() {
			defer group.Done()
			_, results[index] = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member.ID(), office.admin, plain))
		}()
	}
	group.Wait()

	require.NoError(t, results[0])
	require.NoError(t, results[1])
	credential, err := office.world.Credentials.ByUserID(context.Background(), office.member.ID())
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	first, err := office.world.Hasher.Verify(context.Background(), "Temporary-A", credential.Hash())
	require.NoError(t, err)
	second, err := office.world.Hasher.Verify(context.Background(), "Temporary-B", credential.Hash())
	require.NoError(t, err)
	assert.NotEqual(t, first, second, "exactly one of the two passwords is the one that stayed")
}

func TestNewCommandRefusesWhatCannotBePasswordOrIdentify(t *testing.T) {
	tenantID, memberID, adminID := uuid.NewString(), uuid.NewString(), uuid.NewString()

	_, err := resetpassword.NewCommand(tenantID, memberID, adminID, "short", uservo.RoleAdmin.Permissions().Strings(), testTime)
	require.ErrorIs(t, err, password.ErrInvalid)
	for _, ids := range [][3]string{{"", memberID, adminID}, {"x", memberID, adminID}, {tenantID, "", adminID}, {tenantID, "x", adminID}, {tenantID, memberID, ""}, {tenantID, memberID, "x"}} {
		_, err = resetpassword.NewCommand(ids[0], ids[1], ids[2], temporary, uservo.RoleAdmin.Permissions().Strings(), testTime)
		require.ErrorIs(t, err, resetpassword.ErrInvalidCommand, ids)
	}
	_, err = resetpassword.NewCommand(tenantID, memberID, adminID, temporary, uservo.RoleAdmin.Permissions().Strings(), time.Time{})
	require.ErrorIs(t, err, resetpassword.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	office := newOffice(t)
	assert.Panics(t, func() { resetpassword.NewHandler(nil, office.world.Credentials, office.world.Hasher) })
	assert.Panics(t, func() { resetpassword.NewHandler(office.world.Members, nil, office.world.Hasher) })
	assert.Panics(t, func() { resetpassword.NewHandler(office.world.Members, office.world.Credentials, nil) })
}

func (o *office) commandBy(t *testing.T, asker uservo.Permissions, target uservo.UserID) resetpassword.Command {
	t.Helper()
	cmd, err := resetpassword.NewCommand(o.world.Tenant.ID().String(), target.String(), o.admin.ID().String(), temporary, asker.Strings(), testTime.Add(time.Hour))
	require.NoError(t, err)
	return cmd
}

func TestExecuteDoesNotGiveAPasswordToAnAdministratorForWhoMayNotMakeOne(t *testing.T) {
	office := newOffice(t)
	other := office.world.Member(t, "other@acme.com", uservo.RoleAdmin, false)
	before, err := office.world.Credentials.ByUserID(context.Background(), other.ID())
	require.NoError(t, err)
	whoManagesPeople := uservo.NewPermissions(uservo.PermissionManagePeople)

	_, err = office.handler.Execute(context.Background(), office.commandBy(t, whoManagesPeople, other.ID()))

	require.ErrorIs(t, err, uservo.ErrNotAllowedToMakeAdministrators)
	assert.Equal(t, apperr.Forbidden, apperr.Of(err))
	after, err := office.world.Credentials.ByUserID(context.Background(), other.ID())
	require.NoError(t, err)
	assert.Equal(t, before.Hash(), after.Hash(), "the password of the administrator is the same")
	assert.Equal(t, before.MustChange(), after.MustChange())
}

func TestExecuteGivesAPasswordToWhoIsNotAnAdministratorForWhoManagesPeople(t *testing.T) {
	office := newOffice(t)
	maintainer := office.world.Member(t, "maintainer@acme.com", uservo.RoleMaintainer, false)
	whoManagesPeople := uservo.NewPermissions(uservo.PermissionManagePeople)

	_, viewerErr := office.handler.Execute(context.Background(), office.commandBy(t, whoManagesPeople, office.member.ID()))
	_, maintainerErr := office.handler.Execute(context.Background(), office.commandBy(t, whoManagesPeople, maintainer.ID()))

	require.NoError(t, viewerErr)
	require.NoError(t, maintainerErr)
}

func TestExecuteGivesAPasswordToAnAdministratorForWhoMakesAdministrators(t *testing.T) {
	office := newOffice(t)
	other := office.world.Member(t, "other@acme.com", uservo.RoleAdmin, false)

	_, err := office.handler.Execute(context.Background(), office.commandBy(t, uservo.RoleAdmin.Permissions(), other.ID()))

	require.NoError(t, err)
}

func TestExecuteDoesNotGiveAPasswordToADeactivatedAdministratorForWhoMayNotMakeOne(t *testing.T) {
	office := newOffice(t)
	other := office.world.Member(t, "other@acme.com", uservo.RoleAdmin, false)
	office.world.Fake.Deactivate(t, other.ID(), testTime)
	before, err := office.world.Credentials.ByUserID(context.Background(), other.ID())
	require.NoError(t, err)

	_, err = office.handler.Execute(context.Background(), office.commandBy(t, uservo.NewPermissions(uservo.PermissionManagePeople), other.ID()))

	require.ErrorIs(t, err, uservo.ErrNotAllowedToMakeAdministrators)
	after, err := office.world.Credentials.ByUserID(context.Background(), other.ID())
	require.NoError(t, err)
	assert.Equal(t, before.Hash(), after.Hash())
}
