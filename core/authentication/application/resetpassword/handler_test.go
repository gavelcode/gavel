package resetpassword_test

import (
	"context"
	"errors"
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
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

const (
	validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	temporary    = "Temporary-1"
)

type office struct {
	world    authenticationtest.World
	sessions *memauth.SessionRepository
	admin    user.User
	member   user.User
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
		handler:  resetpassword.NewHandler(world.Members, world.Credentials, sessions, world.Hasher),
	}
}

func (o *office) command(t *testing.T, tenantID tenant.TenantID, target, actor user.User, plain string) resetpassword.Command {
	t.Helper()
	cmd, err := resetpassword.NewCommand(tenantID.String(), target.ID().String(), actor.ID().String(), plain, testTime.Add(time.Hour))
	require.NoError(t, err)
	return cmd
}

func (o *office) openSession(t *testing.T, owner user.User) session.Session {
	t.Helper()
	opened := authenticationtest.NewSession(t, validSession, owner.ID(), testTime, testTime.Add(24*time.Hour))
	opened.ClearEvents()
	require.NoError(t, o.sessions.Save(context.Background(), opened))
	return opened
}

func TestExecuteGivesAPersonOfTheOrganizationATemporaryPasswordThatMustBeChanged(t *testing.T) {
	office := newOffice(t)

	result, err := office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member, office.admin, temporary))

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

func TestExecuteEndsTheSessionsOfThePerson(t *testing.T) {
	office := newOffice(t)
	opened := office.openSession(t, office.member)
	credential, err := office.world.Credentials.ByUserID(context.Background(), office.member.ID())
	require.NoError(t, err)
	require.Equal(t, services.Admitted, services.AdmitSession(true, office.member.ActiveSince(), credential, opened, testTime.Add(time.Minute)))

	_, err = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member, office.admin, temporary))

	require.NoError(t, err)
	_, err = office.sessions.ByTokenHash(context.Background(), opened.TokenHash())
	assert.Error(t, err, "the session opened with the old password is gone")
}

type brokenSessions struct {
	repositories.SessionRepository
}

func (brokenSessions) DeleteAllForUser(context.Context, uservo.UserID) error {
	return errors.New("the store went down")
}

func TestASessionLeftBehindWhenTheProcessDiesHalfWayStillIsRefused(t *testing.T) {
	office := newOffice(t)
	opened := office.openSession(t, office.member)
	handler := resetpassword.NewHandler(office.world.Members, office.world.Credentials, brokenSessions{SessionRepository: office.sessions}, office.world.Hasher)

	_, err := handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member, office.admin, temporary))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "end the sessions")
	credential, err := office.world.Credentials.ByUserID(context.Background(), office.member.ID())
	require.NoError(t, err)
	assert.Equal(t, services.Refused, services.AdmitSession(true, office.member.ActiveSince(), credential, opened, testTime.Add(2*time.Hour)))
}

func TestExecuteGivesAMemberWithoutACredentialOne(t *testing.T) {
	office := newOffice(t)
	bare, err := office.world.Members.Add(context.Background(), members.NewMember{
		TenantID: office.world.Tenant.ID(), Email: organizationtest.UserEmail(t, "bare@acme.com"),
		DisplayName: organizationtest.UserDisplayName(t, "Bare"), Role: uservo.RoleViewer, OccurredAt: testTime,
	})
	require.NoError(t, err)
	stored, err := office.world.Users.ByID(context.Background(), bare.Member.UserID)
	require.NoError(t, err)

	_, err = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), stored, office.admin, temporary))

	require.NoError(t, err)
	credential, err := office.world.Credentials.ByUserID(context.Background(), bare.Member.UserID)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
}

func TestExecuteRefusesToGiveYourselfATemporaryPassword(t *testing.T) {
	office := newOffice(t)

	_, err := office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.admin, office.admin, temporary))

	require.ErrorIs(t, err, resetpassword.ErrOwnPassword)
	assert.Contains(t, err.Error(), "asks for the current password")
	credential, err := office.world.Credentials.ByUserID(context.Background(), office.admin.ID())
	require.NoError(t, err)
	assert.False(t, credential.MustChange())
	assert.True(t, testTime.Equal(credential.ChangedAt()))
}

func TestExecuteDoesNotFindWhoBelongsToAnotherOrganizationOrNoOne(t *testing.T) {
	office := newOffice(t)
	elsewhere, err := tenantagg.NewTenant(organizationtest.TenantSlug(t, "elsewhere"), organizationtest.TenantDisplayName(t, "Elsewhere"), testTime)
	require.NoError(t, err)
	elsewhere.ClearEvents()
	require.NoError(t, office.world.Tenants.Save(context.Background(), elsewhere))
	stranger, err := user.NewUser(elsewhere.ID(), organizationtest.UserEmail(t, "stranger@other.com"),
		organizationtest.UserDisplayName(t, "Stranger"), uservo.RoleViewer, testTime)
	require.NoError(t, err)
	stranger.ClearEvents()
	require.NoError(t, office.world.Users.Save(context.Background(), stranger))
	authenticationtest.Credential(t, office.world.Credentials, office.world.Hasher, stranger.ID(), "TheirOwnPass1", false, testTime)
	ghost, err := user.NewUser(office.world.Tenant.ID(), organizationtest.UserEmail(t, "ghost@acme.com"),
		organizationtest.UserDisplayName(t, "Ghost"), uservo.RoleViewer, testTime)
	require.NoError(t, err)

	for _, target := range []user.User{stranger, ghost} {
		_, err = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), target, office.admin, temporary))
		require.ErrorIs(t, err, members.ErrMemberNotFound)
	}
	credential, err := office.world.Credentials.ByUserID(context.Background(), stranger.ID())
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
			_, results[index] = office.handler.Execute(context.Background(), office.command(t, office.world.Tenant.ID(), office.member, office.admin, plain))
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

	_, err := resetpassword.NewCommand(tenantID, memberID, adminID, "short", testTime)
	require.ErrorIs(t, err, password.ErrInvalid)
	for _, ids := range [][3]string{{"", memberID, adminID}, {"x", memberID, adminID}, {tenantID, "", adminID}, {tenantID, "x", adminID}, {tenantID, memberID, ""}, {tenantID, memberID, "x"}} {
		_, err = resetpassword.NewCommand(ids[0], ids[1], ids[2], temporary, testTime)
		require.ErrorIs(t, err, resetpassword.ErrInvalidCommand, ids)
	}
	_, err = resetpassword.NewCommand(tenantID, memberID, adminID, temporary, time.Time{})
	require.ErrorIs(t, err, resetpassword.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	office := newOffice(t)
	assert.Panics(t, func() { resetpassword.NewHandler(nil, office.world.Credentials, office.sessions, office.world.Hasher) })
	assert.Panics(t, func() { resetpassword.NewHandler(office.world.Members, nil, office.sessions, office.world.Hasher) })
	assert.Panics(t, func() {
		resetpassword.NewHandler(office.world.Members, office.world.Credentials, nil, office.world.Hasher)
	})
	assert.Panics(t, func() { resetpassword.NewHandler(office.world.Members, office.world.Credentials, office.sessions, nil) })
}
