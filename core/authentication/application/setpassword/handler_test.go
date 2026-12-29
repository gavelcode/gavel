package setpassword_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type setup struct {
	credentials  *memauth.PasswordCredentialRepository
	tokens       *memauth.APITokenRepository
	users        *memorg.UserRepository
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
	tokens := memauth.NewAPITokenRepository()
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
		credentials: credentials, tokens: tokens, users: users, sessions: sessions, hasher: hasher, userID: userID, organization: organization,
		tenantID: tenantID,
		handler:  setpassword.NewHandler(organization, credentials, sessions, hasher, tokens, memauth.NewAPITokenFinder(tokens), memauth.NewPasswordOriginFinder(credentials)),
	}
}

func mustProvision(t *testing.T) provision.Command {
	t.Helper()
	cmd, err := provision.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	return cmd
}

func TestExecuteReplacesThePasswordWithATemporaryOneThatMustBeChanged(t *testing.T) {
	world := newSetup(t)
	cmd, err := setpassword.NewCommand("acme", "Admin@Acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := world.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, world.userID.String(), result.UserID)
	credential, err := world.credentials.ByUserID(context.Background(), world.userID)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	assert.True(t, testTime.Add(time.Hour).Equal(credential.ChangedAt()))
	ok, err := world.hasher.Verify(context.Background(), "Temporary-1", credential.Hash())
	require.NoError(t, err)
	assert.True(t, ok)
	old, err := world.hasher.Verify(context.Background(), "OriginalPass1!", credential.Hash())
	require.NoError(t, err)
	assert.False(t, old)
}

func TestExecuteEndsTheSessionsOfThePerson(t *testing.T) {
	world := newSetup(t)
	token, err := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	open, err := session.NewSession(token, world.userID, testTime, testTime.Add(time.Hour*24), testTime)
	require.NoError(t, err)
	require.NoError(t, world.sessions.Save(context.Background(), open))
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	_, err = world.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	_, err = world.sessions.ByTokenHash(context.Background(), sessionvo.HashToken(token))
	assert.Error(t, err, "the sessions opened with the old password are gone")
}

func TestExecuteGivesAMemberWithoutACredentialOne(t *testing.T) {
	world := newSetup(t)
	other := world.memberWithoutCredential(t)
	cmd, err := setpassword.NewCommand("acme", "other@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := world.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, other.String(), result.UserID)
	credential, err := world.credentials.ByUserID(context.Background(), other)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	require.Len(t, result.Events, 2)
	assert.Equal(t, passwordcredential.EventNamePasswordSet, result.Events[0].Name)
	assert.Equal(t, user.EventNameUserActivated, result.Events[1].Name)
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
	return added.Member.UserID
}

func TestExecuteSaysWhenThereIsNoSuchMember(t *testing.T) {
	world := newSetup(t)
	cmd, err := setpassword.NewCommand("acme", "nobody@acme.com", "Temporary-1", false, testTime)
	require.NoError(t, err)

	_, err = world.handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, members.ErrMemberNotFound)
}

func TestNewCommandRefusesWhatCannotBePasswordOrIdentify(t *testing.T) {
	_, err := setpassword.NewCommand("acme", "admin@acme.com", "short", false, testTime)
	require.ErrorIs(t, err, password.ErrInvalid)
	_, err = setpassword.NewCommand("", "admin@acme.com", "Temporary-1", false, testTime)
	require.ErrorIs(t, err, setpassword.ErrInvalidCommand)
	_, err = setpassword.NewCommand("acme", " ", "Temporary-1", false, testTime)
	require.ErrorIs(t, err, setpassword.ErrInvalidCommand)
	_, err = setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", false, time.Time{})
	require.ErrorIs(t, err, setpassword.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	world := newSetup(t)
	organization := authenticationtest.Members(memorg.NewTenantRepository(), memorg.NewUserRepository())
	finder := memauth.NewAPITokenFinder(world.tokens)
	origins := memauth.NewPasswordOriginFinder(world.credentials)
	assert.Panics(t, func() {
		setpassword.NewHandler(nil, world.credentials, world.sessions, world.hasher, world.tokens, finder, origins)
	})
	assert.Panics(t, func() {
		setpassword.NewHandler(organization, nil, world.sessions, world.hasher, world.tokens, finder, origins)
	})
	assert.Panics(t, func() {
		setpassword.NewHandler(organization, world.credentials, nil, world.hasher, world.tokens, finder, origins)
	})
	assert.Panics(t, func() {
		setpassword.NewHandler(organization, world.credentials, world.sessions, nil, world.tokens, finder, origins)
	})
	assert.Panics(t, func() {
		setpassword.NewHandler(organization, world.credentials, world.sessions, world.hasher, nil, finder, origins)
	})
	assert.Panics(t, func() {
		setpassword.NewHandler(organization, world.credentials, world.sessions, world.hasher, world.tokens, nil, origins)
	})
	assert.Panics(t, func() {
		setpassword.NewHandler(organization, world.credentials, world.sessions, world.hasher, world.tokens, finder, nil)
	})
}

func (s *setup) issue(t *testing.T, name string, endsAt time.Time) {
	t.Helper()
	secrets := memauth.NewFakeSecretGenerator()
	random, err := secrets.NewRandomSecret()
	require.NoError(t, err)
	secret, err := apitokenvo.NewSecretFromRandom(random)
	require.NoError(t, err)
	token, err := apitoken.NewAPIToken(secret, s.tenantID, s.userID, authenticationtest.APITokenName(t, name),
		apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime.Add(-time.Hour), endsAt)
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, s.tokens.Save(context.Background(), token))
}

func (s *setup) deactivate(t *testing.T) {
	t.Helper()
	current, err := s.users.ByID(context.Background(), s.userID)
	require.NoError(t, err)
	if current.IsPending() {
		require.NoError(t, current.Admit(testTime))
	}
	require.NoError(t, current.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime.Add(time.Minute)))
	current.ClearEvents()
	require.NoError(t, s.users.Save(context.Background(), current))
}

func (s *setup) revokeTokens(t *testing.T) setpassword.Result {
	t.Helper()
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", true, testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := s.handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func tokenNames(tokens []listmytokens.TokenSummary) []string {
	names := make([]string, 0, len(tokens))
	for _, token := range tokens {
		names = append(names, token.Name)
	}
	return names
}

func TestExecuteRevokesTheTokensWhenAskedAndSaysHowMany(t *testing.T) {
	world := newSetup(t)
	world.issue(t, "first", time.Time{})
	world.issue(t, "second", testTime.Add(48*time.Hour))
	world.issue(t, "ended", testTime)

	result := world.revokeTokens(t)

	assert.Equal(t, 2, result.Revoked)
	assert.Empty(t, result.NotRevoked)
	assert.Empty(t, result.Standing.Working)
	assert.Empty(t, result.Standing.OnHold)
	assert.Empty(t, result.Standing.Refused)
}

func TestExecuteRevokesTheTokensOfAPersonWhoIsNotActive(t *testing.T) {
	world := newSetup(t)
	world.issue(t, "first", time.Time{})
	world.deactivate(t)

	result := world.revokeTokens(t)

	assert.Equal(t, 1, result.Revoked)
	assert.Empty(t, result.Standing.Refused)
}

func TestExecuteLeavesTheTokensAloneWhenNotAskedAndSaysHowTheyStand(t *testing.T) {
	world := newSetup(t)
	world.issue(t, "held", time.Time{})
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := world.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Zero(t, result.Revoked)
	assert.Equal(t, []string{"held"}, tokenNames(result.Standing.OnHold))
}

func TestExecuteSaysWhichTokensAreRefusedWhileThePersonIsNotActive(t *testing.T) {
	world := newSetup(t)
	world.issue(t, "refused", time.Time{})
	world.deactivate(t)
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := world.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"refused"}, tokenNames(result.Standing.Refused))
	assert.Empty(t, result.Standing.OnHold)
}

type failingFinder struct{}

func (failingFinder) ListOfUser(context.Context, uservo.UserID, int, int) ([]listmytokens.TokenRecord, int, error) {
	return nil, 0, errors.New("the database went away")
}

func TestExecuteSaysWhetherTheStandingOfTheTokensIsKnown(t *testing.T) {
	world := newSetup(t)
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)
	counted, err := world.handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	blind := setpassword.NewHandler(world.organization, world.credentials, world.sessions, world.hasher, world.tokens, failingFinder{}, memauth.NewPasswordOriginFinder(world.credentials))
	uncounted, err := blind.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.True(t, counted.StandingKnown)
	assert.False(t, uncounted.StandingKnown)
	assert.True(t, uncounted.PasswordStored)
	assert.NotEmpty(t, uncounted.UserID)
}

type sessionsThatCannotBeEnded struct {
	repositories.SessionRepository
}

func (sessionsThatCannotBeEnded) DeleteAllForUser(context.Context, uservo.UserID) error {
	return errors.New("the database went away")
}

func TestExecuteSaysThePasswordWasStoredWhenSomethingAfterwardsFails(t *testing.T) {
	world := newSetup(t)
	handler := setpassword.NewHandler(world.organization, world.credentials, sessionsThatCannotBeEnded{world.sessions}, world.hasher, world.tokens, memauth.NewAPITokenFinder(world.tokens), memauth.NewPasswordOriginFinder(world.credentials))
	cmd, err := setpassword.NewCommand("acme", "admin@acme.com", "Temporary-1", false, testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the database went away")
	assert.Equal(t, world.userID.String(), result.UserID)
	assert.True(t, result.PasswordStored)
	credential, stored := world.credentials.ByUserID(context.Background(), world.userID)
	require.NoError(t, stored)
	ok, verifyErr := world.hasher.Verify(context.Background(), "Temporary-1", credential.Hash())
	require.NoError(t, verifyErr)
	assert.True(t, ok)
}
