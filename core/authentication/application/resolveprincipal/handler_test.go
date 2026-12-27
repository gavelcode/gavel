package resolveprincipal_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	authenticationtest "github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

const (
	validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	validSecret  = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

type setup struct {
	world       authenticationtest.World
	users       *memorg.UserRepository
	credentials *memauth.PasswordCredentialRepository
	sessions    *memauth.SessionRepository
	tokens      *memauth.APITokenRepository
	user        user.User
	handler     *resolveprincipal.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	world := authenticationtest.NewWorld(t, testTime)
	seededUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	sessions := memauth.NewSessionRepository()
	tokens := memauth.NewAPITokenRepository()

	return &setup{
		world:       world,
		users:       world.Users,
		credentials: world.Credentials,
		sessions:    sessions,
		tokens:      tokens,
		user:        seededUser,
		handler:     resolveprincipal.NewHandler(world.Members, world.Credentials, sessions, tokens, slog.New(slog.DiscardHandler)),
	}
}

func mustPassword(t *testing.T, raw string) password.Password {
	t.Helper()
	p, err := password.NewPassword(raw)
	require.NoError(t, err)
	return p
}

func TestExecuteResolvesViaCookie(t *testing.T) {
	setup := newSetup(t)
	sess := authenticationtest.NewSession(t, validSession, setup.user.ID(), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.Equal(t, setup.user.ID().String(), p.UserID)
	assert.False(t, p.ViaAPIToken)
	assert.Equal(t, uservo.RoleAdmin.Permissions().Strings(), p.Permissions)
}

func TestExecuteGivesASessionWhatItsRoleMay(t *testing.T) {
	for _, role := range []uservo.Role{uservo.RoleViewer, uservo.RoleMaintainer, uservo.RoleAdmin} {
		t.Run(role.String(), func(t *testing.T) {
			setup := newSetup(t)
			member := setup.world.Member(t, "bob@example.com", role, false)
			sess := authenticationtest.NewSession(t, validSession, member.ID(), testTime, testTime.Add(time.Hour))
			sess.ClearEvents()
			require.NoError(t, setup.sessions.Save(context.Background(), sess))

			query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(time.Minute))
			require.NoError(t, err)
			p, err := setup.handler.Execute(context.Background(), query)

			require.NoError(t, err)
			assert.Equal(t, role.Permissions().Strings(), p.Permissions)
		})
	}
}

func TestExecuteResolvesViaBearer(t *testing.T) {
	setup := newSetup(t)
	secret := authenticationtest.APITokenSecret(t, validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	resolved, err := setup.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.Equal(t, setup.user.ID().String(), resolved.UserID)
	assert.True(t, resolved.ViaAPIToken)
	assert.Equal(t, tok.ID().String(), resolved.APITokenID)
	assert.Equal(t, []string{"view_results", "read_for_judging", "submit_results"}, resolved.Permissions)
	assert.Equal(t, "it needs the project_sync scope", resolved.WhyNot["sync_projects"])
	assert.Equal(t, "it needs the admin scope", resolved.WhyNot["manage_people"])
	assert.NotContains(t, resolved.WhyNot, "submit_results")
}

func TestExecuteSaysWhySomethingIsNotAllowedToATokenWhoseOwnerLostTheRole(t *testing.T) {
	setup := newSetup(t)
	secret := authenticationtest.APITokenSecret(t, validSecret)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeAdmin}
	tok, err := apitoken.NewAPIToken(secret, tenant.NewTenantID(uuid.New()), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))
	demoted, err := user.ReconstituteUser(setup.user.ID(), setup.user.TenantID(), setup.user.Email(), setup.user.DisplayName(),
		uservo.RoleViewer, true, false, setup.user.CreatedAt(), setup.user.ActiveSince(), setup.user.Version())
	require.NoError(t, err)
	require.NoError(t, setup.users.Save(context.Background(), demoted))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "the role of its owner does not allow it", p.WhyNot["manage_people"])
}

func TestExecuteGivesATokenOnlyWhatTheScopesTheOwnerRoleMayHoldGive(t *testing.T) {
	tests := []struct {
		role uservo.Role
		want []string
	}{
		{role: uservo.RoleAdmin, want: uservo.RoleAdmin.Permissions().Strings()},
		{role: uservo.RoleMaintainer, want: []string{"view_results", "read_for_judging", "submit_results"}},
		{role: uservo.RoleViewer, want: []string{"view_results", "read_for_judging"}},
	}

	for _, tcase := range tests {
		t.Run(tcase.role.String(), func(t *testing.T) {
			setup := newSetup(t)
			secret, err := apitokenvo.NewSecret(validSecret)
			require.NoError(t, err)
			scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead, apitokenvo.ScopeProjectSync, apitokenvo.ScopeAdmin}
			tok, err := apitoken.NewAPIToken(secret, setup.user.TenantID(), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
			require.NoError(t, err)
			tok.ClearEvents()
			require.NoError(t, setup.tokens.Save(context.Background(), tok))

			owner, err := user.ReconstituteUser(setup.user.ID(), setup.user.TenantID(), setup.user.Email(), setup.user.DisplayName(),
				tcase.role, true, false, setup.user.CreatedAt(), setup.user.ActiveSince(), setup.user.Version())
			require.NoError(t, err)
			require.NoError(t, setup.users.Save(context.Background(), owner))

			query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
			require.NoError(t, err)
			p, err := setup.handler.Execute(context.Background(), query)
			require.NoError(t, err)
			assert.Equal(t, tcase.role.String(), p.Role)
			assert.Equal(t, tcase.want, p.Permissions)
		})
	}
}

func TestExecuteLetsAnAdministratorTokenThatOnlyHoldsAdminViewResults(t *testing.T) {
	setup := newSetup(t)
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	tok, err := apitoken.NewAPIToken(secret, setup.user.TenantID(), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeAdmin}, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))
	admin, err := user.ReconstituteUser(setup.user.ID(), setup.user.TenantID(), setup.user.Email(), setup.user.DisplayName(),
		uservo.RoleAdmin, true, false, setup.user.CreatedAt(), setup.user.ActiveSince(), setup.user.Version())
	require.NoError(t, err)
	require.NoError(t, setup.users.Save(context.Background(), admin))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"view_results", "read_for_judging", "administer_projects", "manage_people", "manage_own_credentials"}, p.Permissions)
}

func TestExecuteSaysWhenTheTokenEnds(t *testing.T) {
	setup := newSetup(t)
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	ends := testTime.Add(time.Hour)
	tok, err := apitoken.NewAPIToken(secret, setup.user.TenantID(), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime, ends)
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.True(t, ends.Equal(p.APITokenEndsAt))
}

func TestExecuteSaysNoEndForATokenWithoutOneAndForASession(t *testing.T) {
	setup := newSetup(t)
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	tok, err := apitoken.NewAPIToken(secret, setup.user.TenantID(), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime, time.Time{})
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))
	sess := authenticationtest.NewSession(t, validSession, setup.user.ID(), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	tokenQuery, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	viaToken, err := setup.handler.Execute(context.Background(), tokenQuery)
	require.NoError(t, err)
	sessionQuery, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(time.Minute))
	require.NoError(t, err)
	viaSession, err := setup.handler.Execute(context.Background(), sessionQuery)
	require.NoError(t, err)

	assert.True(t, viaToken.APITokenEndsAt.IsZero())
	assert.True(t, viaSession.APITokenEndsAt.IsZero())
}

func TestExecuteRejectsNoCredentials(t *testing.T) {
	setup := newSetup(t)
	query, err := resolveprincipal.NewQuery("", "", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsExpiredSession(t *testing.T) {
	setup := newSetup(t)
	sess := authenticationtest.NewSession(t, validSession, setup.user.ID(), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(2*time.Hour))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsRevokedToken(t *testing.T) {
	setup := newSetup(t)
	secret := authenticationtest.APITokenSecret(t, validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	require.NoError(t, tok.Revoke(testTime.Add(time.Minute)))
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(2*time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsInactiveUser(t *testing.T) {
	setup := newSetup(t)
	require.NoError(t, setup.user.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime.Add(time.Minute)))
	setup.user.ClearEvents()
	require.NoError(t, setup.users.Save(context.Background(), setup.user))

	sess := authenticationtest.NewSession(t, validSession, setup.user.ID(), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(2*time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsMalformedCredentials(t *testing.T) {
	setup := newSetup(t)
	query, err := resolveprincipal.NewQuery("not-a-token", "", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)

	query, err = resolveprincipal.NewQuery("", "not-a-bearer", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteBearerTakesPrecedenceOverCookie(t *testing.T) {
	setup := newSetup(t)
	secret := authenticationtest.APITokenSecret(t, validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, err := resolveprincipal.NewQuery(validSession, validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.True(t, p.ViaAPIToken, "when both credentials are presented, bearer wins")
}

func TestExecuteRejectsBearerTokenNotFound(t *testing.T) {
	setup := newSetup(t)
	unknownSecret := "gav_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	query, err := resolveprincipal.NewQuery("", unknownSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsBearerTokenUserNotFound(t *testing.T) {
	setup := newSetup(t)
	secret := authenticationtest.APITokenSecret(t, validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	orphanUserID := uservo.NewUserID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, orphanUserID, authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsCookieSessionNotFound(t *testing.T) {
	setup := newSetup(t)
	unknownCookie := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	query, err := resolveprincipal.NewQuery(unknownCookie, "", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsCookieSessionUserNotFound(t *testing.T) {
	setup := newSetup(t)
	orphanUserID := uservo.NewUserID(uuid.New())
	sess := authenticationtest.NewSession(t, validSession, orphanUserID, testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestNewQueryRejectsZeroTime(t *testing.T) {
	_, err := resolveprincipal.NewQuery("c", "b", time.Time{})
	require.Error(t, err)
	require.ErrorIs(t, err, resolveprincipal.ErrInvalidQuery)
}

func (s *setup) passwordSetAt(t *testing.T) time.Time {
	t.Helper()
	credential, err := s.credentials.ByUserID(context.Background(), s.user.ID())
	require.NoError(t, err)
	return credential.ChangedAt()
}

func (s *setup) openSession(t *testing.T, at time.Time) {
	t.Helper()
	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	opened, err := session.NewSession(tok, s.user.ID(), at, at.Add(24*time.Hour), s.passwordSetAt(t))
	require.NoError(t, err)
	opened.ClearEvents()
	require.NoError(t, s.sessions.Save(context.Background(), opened))
}

func (s *setup) issueToken(t *testing.T) {
	t.Helper()
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	issued, err := apitoken.NewAPIToken(secret, s.user.TenantID(), s.user.ID(), authenticationtest.APITokenName(t, "ci-bot"),
		apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime, time.Time{})
	require.NoError(t, err)
	issued.ClearEvents()
	require.NoError(t, s.tokens.Save(context.Background(), issued))
}

func (s *setup) resolve(t *testing.T, cookie, bearer string, at time.Time) (resolveprincipal.Principal, error) {
	t.Helper()
	query, err := resolveprincipal.NewQuery(cookie, bearer, at)
	require.NoError(t, err)
	principal, err := s.handler.Execute(context.Background(), query)
	if err != nil {
		return resolveprincipal.Principal{}, fmt.Errorf("resolve the principal: %w", err)
	}
	return principal, nil
}

func TestExecuteRefusesTheSessionAndTheTokenOfASuspendedTenant(t *testing.T) {
	setup := newSetup(t)
	setup.openSession(t, testTime)
	setup.issueToken(t)
	_, err := setup.resolve(t, validSession, "", testTime.Add(time.Minute))
	require.NoError(t, err, "admitted before the tenant is suspended")

	setup.world.Suspend(t)

	_, err = setup.resolve(t, validSession, "", testTime.Add(2*time.Minute))
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
	_, err = setup.resolve(t, "", validSecret, testTime.Add(2*time.Minute))
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRefusesASessionOpenedBeforeThePasswordLastChanged(t *testing.T) {
	setup := newSetup(t)
	setup.openSession(t, testTime.Add(time.Minute))
	credential, err := setup.credentials.ByUserID(context.Background(), setup.user.ID())
	require.NoError(t, err)
	hash, err := setup.world.Hasher.Hash(context.Background(), mustPassword(t, "brand-new-pass"))
	require.NoError(t, err)
	require.NoError(t, credential.Change(hash, testTime.Add(time.Hour)))
	credential.ClearEvents()
	require.NoError(t, setup.credentials.Save(context.Background(), credential))

	_, err = setup.resolve(t, validSession, "", testTime.Add(2*time.Hour))

	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteKeepsTheTokenWorkingAfterThePasswordChanged(t *testing.T) {
	setup := newSetup(t)
	setup.issueToken(t)
	credential, err := setup.credentials.ByUserID(context.Background(), setup.user.ID())
	require.NoError(t, err)
	hash, err := setup.world.Hasher.Hash(context.Background(), mustPassword(t, "brand-new-pass"))
	require.NoError(t, err)
	require.NoError(t, credential.Change(hash, testTime.Add(time.Hour)))
	credential.ClearEvents()
	require.NoError(t, setup.credentials.Save(context.Background(), credential))

	principal, err := setup.resolve(t, "", validSecret, testTime.Add(2*time.Hour))

	require.NoError(t, err)
	assert.True(t, principal.ViaAPIToken)
}

func TestExecuteFlagsWhoMustChangeThePassword(t *testing.T) {
	setup := newSetup(t)
	credential, err := setup.credentials.ByUserID(context.Background(), setup.user.ID())
	require.NoError(t, err)
	hash, err := setup.world.Hasher.Hash(context.Background(), mustPassword(t, "temporary-pass"))
	require.NoError(t, err)
	require.NoError(t, credential.ReplaceWithTemporary(hash, testTime))
	credential.ClearEvents()
	require.NoError(t, setup.credentials.Save(context.Background(), credential))
	setup.openSession(t, testTime.Add(time.Minute))
	setup.issueToken(t)

	viaSession, err := setup.resolve(t, validSession, "", testTime.Add(2*time.Minute))
	require.NoError(t, err)
	viaToken, err := setup.resolve(t, "", validSecret, testTime.Add(2*time.Minute))
	require.NoError(t, err)

	assert.True(t, viaSession.MustChangePassword)
	assert.True(t, viaToken.MustChangePassword)
}

func TestExecuteRecordsTheUseOfATokenAtMostOncePerHour(t *testing.T) {
	setup := newSetup(t)
	setup.issueToken(t)
	storedUse := func() time.Time {
		stored, err := setup.tokens.ByTokenHash(context.Background(), hashOfValidSecret(t))
		require.NoError(t, err)
		return stored.LastUsedAt()
	}

	first := testTime.Add(time.Minute)
	_, err := setup.resolve(t, "", validSecret, first)
	require.NoError(t, err)
	assert.Equal(t, first, storedUse())

	_, err = setup.resolve(t, "", validSecret, first.Add(59*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, first, storedUse(), "a use within the hour is not recorded again")

	later := first.Add(time.Hour)
	_, err = setup.resolve(t, "", validSecret, later)
	require.NoError(t, err)
	assert.Equal(t, later, storedUse())
}

func hashOfValidSecret(t *testing.T) apitokenvo.SecretHash {
	t.Helper()
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	return apitokenvo.HashSecret(secret)
}

type revokedBeforeTheUseIsSaved struct {
	*memauth.APITokenRepository
	revoke func()
}

func (r *revokedBeforeTheUseIsSaved) Save(ctx context.Context, token apitoken.APIToken) error {
	if r.revoke != nil {
		revoke := r.revoke
		r.revoke = nil
		revoke()
	}
	if err := r.APITokenRepository.Save(ctx, token); err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	return nil
}

func TestExecuteNeverBringsBackATokenRevokedWhileItsUseWasBeingRecorded(t *testing.T) {
	setup := newSetup(t)
	setup.issueToken(t)
	racing := &revokedBeforeTheUseIsSaved{APITokenRepository: setup.tokens}
	racing.revoke = func() {
		stored, err := setup.tokens.ByTokenHash(context.Background(), hashOfValidSecret(t))
		require.NoError(t, err)
		require.NoError(t, stored.Revoke(testTime.Add(time.Minute)))
		require.NoError(t, setup.tokens.Save(context.Background(), stored))
	}
	handler := resolveprincipal.NewHandler(setup.world.Members, setup.world.Credentials, setup.sessions, racing, slog.New(slog.DiscardHandler))
	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(2*time.Minute))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	require.NoError(t, err, "the conflict is ignored")
	stored, err := setup.tokens.ByTokenHash(context.Background(), hashOfValidSecret(t))
	require.NoError(t, err)
	assert.True(t, stored.IsRevoked())
	_, err = setup.resolve(t, "", validSecret, testTime.Add(3*time.Minute))
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func (s *setup) suspendAndReactivateTheOrganization(t *testing.T, suspendedAt, reactivatedAt time.Time) {
	t.Helper()
	home, err := s.world.Tenants.ByID(context.Background(), s.user.TenantID())
	require.NoError(t, err)
	require.NoError(t, home.Suspend(suspendedAt))
	require.NoError(t, home.Activate(reactivatedAt))
	home.ClearEvents()
	require.NoError(t, s.world.Tenants.Save(context.Background(), home))
}

func TestExecuteDoesNotGiveBackTheSessionsOfAnOrganizationThatWasSuspended(t *testing.T) {
	setup := newSetup(t)
	sess := authenticationtest.NewSession(t, validSession, setup.user.ID(), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))
	setup.suspendAndReactivateTheOrganization(t, testTime.Add(10*time.Minute), testTime.Add(20*time.Minute))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(30*time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)

	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteLetsASessionOpenedAfterTheOrganizationCameBackIn(t *testing.T) {
	setup := newSetup(t)
	setup.suspendAndReactivateTheOrganization(t, testTime.Add(10*time.Minute), testTime.Add(20*time.Minute))
	sess, err := session.NewSession(authenticationtest.SessionToken(t, validSession), setup.user.ID(), testTime.Add(25*time.Minute), testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(30*time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)

	require.NoError(t, err)
}

func TestExecuteGivesBackTheTokensOfAnOrganizationThatWasSuspended(t *testing.T) {
	setup := newSetup(t)
	secret := authenticationtest.APITokenSecret(t, validSecret)
	tok, err := apitoken.NewAPIToken(secret, setup.user.TenantID(), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"),
		apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))
	setup.suspendAndReactivateTheOrganization(t, testTime.Add(10*time.Minute), testTime.Add(20*time.Minute))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(30*time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), query)

	require.NoError(t, err)
}

type failingToSaveTheUse struct {
	*memauth.APITokenRepository
}

func (r *failingToSaveTheUse) Save(context.Context, apitoken.APIToken) error {
	return errors.New("the store only reads")
}

func TestExecuteDoesNotRefuseAnAdmittedTokenBecauseItsUseCouldNotBeNoted(t *testing.T) {
	setup := newSetup(t)
	setup.issueToken(t)
	var logged bytes.Buffer
	handler := resolveprincipal.NewHandler(setup.world.Members, setup.world.Credentials, setup.sessions,
		&failingToSaveTheUse{APITokenRepository: setup.tokens}, slog.New(slog.NewTextHandler(&logged, nil)))
	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(2*time.Minute))
	require.NoError(t, err)

	principal, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.True(t, principal.ViaAPIToken)
	assert.Contains(t, logged.String(), "the store only reads")
	assert.Contains(t, logged.String(), "level=WARN")
}

func TestNewHandlerPanicsWithoutALogger(t *testing.T) {
	setup := newSetup(t)

	assert.Panics(t, func() {
		resolveprincipal.NewHandler(setup.world.Members, setup.world.Credentials, setup.sessions, setup.tokens, nil)
	})
}
