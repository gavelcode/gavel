package setpassword_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type setup struct {
	credentials  *memauth.PasswordCredentialRepository
	sessions     *memauth.SessionRepository
	hasher       *memauth.FakeHasher
	userID       uservo.UserID
	organization members.Members
	tenantID     tenantvo.TenantID
	handler      *setpassword.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	sessions := memauth.NewSessionRepository()
	hasher := memauth.NewFakeHasher()
	organization := authenticationtest.Members(tenants, users)

	created, err := provision.NewHandler(memorg.NewProvisioner(tenants, users)).Execute(context.Background(),
		mustProvision(t))
	require.NoError(t, err)
	userID, err := uservo.ParseUserID(created.AdminUserID)
	require.NoError(t, err)
	tenantID, err := tenantvo.ParseTenantID(created.TenantID)
	require.NoError(t, err)
	authenticationtest.Credential(t, credentials, hasher, userID, "OriginalPass1!", false, testTime)
	return &setup{
		credentials: credentials, sessions: sessions, hasher: hasher, userID: userID, organization: organization,
		tenantID: tenantID,
		handler:  setpassword.NewHandler(organization, credentials, sessions, hasher),
	}
}

func mustProvision(t *testing.T) provision.Command {
	t.Helper()
	cmd, err := provision.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	return cmd
}

func TestExecuteReplacesThePasswordWithATemporaryOneThatMustBeChanged(t *testing.T) {
	s := newSetup(t)
	cmd, err := setpassword.NewCommand("acme", "Admin@Acme.com", "Temporary-1", testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := s.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, s.userID.String(), result.UserID)
	credential, err := s.credentials.ByUserID(context.Background(), s.userID)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	assert.True(t, testTime.Add(time.Hour).Equal(credential.ChangedAt()))
	ok, err := s.hasher.Verify(context.Background(), "Temporary-1", credential.Hash())
	require.NoError(t, err)
	assert.True(t, ok)
	old, err := s.hasher.Verify(context.Background(), "OriginalPass1!", credential.Hash())
	require.NoError(t, err)
	assert.False(t, old)
}

func TestExecuteEndsTheSessionsOfThePerson(t *testing.T) {
	s := newSetup(t)
	token, err := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	open, err := session.NewSession(token, s.userID, testTime, testTime.Add(time.Hour*24))
	require.NoError(t, err)
	require.NoError(t, s.sessions.Save(context.Background(), open))
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", testTime.Add(time.Hour))
	require.NoError(t, err)

	_, err = s.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	_, err = s.sessions.ByTokenHash(context.Background(), sessionvo.HashToken(token))
	assert.Error(t, err, "the sessions opened with the old password are gone")
}

func TestExecuteGivesAMemberWithoutACredentialOne(t *testing.T) {
	s := newSetup(t)
	other := s.memberWithoutCredential(t)
	cmd, err := setpassword.NewCommand("acme", "other@acme.com", "Temporary-1", testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := s.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, other.String(), result.UserID)
	credential, err := s.credentials.ByUserID(context.Background(), other)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
}

func (s *setup) memberWithoutCredential(t *testing.T) uservo.UserID {
	t.Helper()
	email, err := uservo.NewEmail("other@acme.com")
	require.NoError(t, err)
	name, err := uservo.NewDisplayName("Other")
	require.NoError(t, err)
	added, err := s.organization.Add(context.Background(), members.NewMember{
		TenantID: s.tenantID, Email: email, DisplayName: name, Role: uservo.RoleViewer, OccurredAt: testTime,
	})
	require.NoError(t, err)
	return added.UserID
}

func TestExecuteSaysWhenThereIsNoSuchMember(t *testing.T) {
	s := newSetup(t)
	cmd, err := setpassword.NewCommand("acme", "nobody@acme.com", "Temporary-1", testTime)
	require.NoError(t, err)

	_, err = s.handler.Execute(context.Background(), cmd)

	assert.ErrorIs(t, err, members.ErrMemberNotFound)
}

func TestNewCommandRefusesWhatCannotBePasswordOrIdentify(t *testing.T) {
	_, err := setpassword.NewCommand("acme", "admin@acme.com", "short", testTime)
	assert.ErrorIs(t, err, password.ErrInvalid)
	_, err = setpassword.NewCommand("", "admin@acme.com", "Temporary-1", testTime)
	assert.ErrorIs(t, err, setpassword.ErrInvalidCommand)
	_, err = setpassword.NewCommand("acme", " ", "Temporary-1", testTime)
	assert.ErrorIs(t, err, setpassword.ErrInvalidCommand)
	_, err = setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", time.Time{})
	assert.ErrorIs(t, err, setpassword.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	s := newSetup(t)
	organization := authenticationtest.Members(memorg.NewTenantRepository(), memorg.NewUserRepository())
	assert.Panics(t, func() { setpassword.NewHandler(nil, s.credentials, s.sessions, s.hasher) })
	assert.Panics(t, func() { setpassword.NewHandler(organization, nil, s.sessions, s.hasher) })
	assert.Panics(t, func() { setpassword.NewHandler(organization, s.credentials, nil, s.hasher) })
	assert.Panics(t, func() { setpassword.NewHandler(organization, s.credentials, s.sessions, nil) })
}
