package resolveprincipal_test

import (
	"context"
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
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	organizationtest "github.com/usegavel/gavel/core/organization/organizationtest"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

const (
	validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	validSecret  = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

type setup struct {
	users    *memorg.UserRepository
	sessions *memauth.SessionRepository
	tokens   *memauth.APITokenRepository
	user     user.User
	handler  *resolveprincipal.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	users := memorg.NewUserRepository()
	sessions := memauth.NewSessionRepository()
	tokens := memauth.NewAPITokenRepository()

	tenantID := tenant.NewTenantID(uuid.New())
	email, _ := uservo.NewEmail("alice@example.com")
	hash, _ := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	seededUser, err := user.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, hash, organizationtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	seededUser.ClearEvents()
	require.NoError(t, users.Save(context.Background(), seededUser))

	return &setup{
		users:    users,
		sessions: sessions,
		tokens:   tokens,
		user:     seededUser,
		handler:  resolveprincipal.NewHandler(users, sessions, tokens),
	}
}

func TestExecuteResolvesViaCookie(t *testing.T) {
	setup := newSetup(t)
	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, setup.user.ID(), authenticationtest.UserAgent("ua"), authenticationtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, err := resolveprincipal.NewQuery(validSession, "", testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.Equal(t, setup.user.ID().String(), p.UserID)
	assert.False(t, p.ViaAPIToken)
	assert.Empty(t, p.Scopes)
}

func TestExecuteResolvesViaBearer(t *testing.T) {
	setup := newSetup(t)
	secret, _ := apitokenvo.NewSecret(validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, _ := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	p, err := setup.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.Equal(t, setup.user.ID().String(), p.UserID)
	assert.True(t, p.ViaAPIToken)
	assert.Equal(t, tok.ID().String(), p.APITokenID)
	assert.ElementsMatch(t, []string{"ingest", "read"}, p.Scopes)
}

func TestExecuteKeepsOnlyTheScopesTheOwnerRoleMayHold(t *testing.T) {
	tests := []struct {
		role uservo.Role
		want []string
	}{
		{role: uservo.RoleAdmin, want: []string{"ingest", "read", "project_sync", "admin"}},
		{role: uservo.RoleMaintainer, want: []string{"ingest", "read"}},
		{role: uservo.RoleViewer, want: []string{"read"}},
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
				tcase.role, setup.user.PasswordHash(), false, true, setup.user.CreatedAt(), setup.user.LastLoginAt())
			require.NoError(t, err)
			require.NoError(t, setup.users.Save(context.Background(), owner))

			query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
			require.NoError(t, err)
			p, err := setup.handler.Execute(context.Background(), query)
			require.NoError(t, err)
			assert.Equal(t, tcase.role.String(), p.Role)
			assert.ElementsMatch(t, tcase.want, p.Scopes)
		})
	}
}

func TestExecutePublishesReadForAnAdministratorTokenThatOnlyHoldsAdmin(t *testing.T) {
	setup := newSetup(t)
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	tok, err := apitoken.NewAPIToken(secret, setup.user.TenantID(), setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeAdmin}, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))
	admin, err := user.ReconstituteUser(setup.user.ID(), setup.user.TenantID(), setup.user.Email(), setup.user.DisplayName(),
		uservo.RoleAdmin, setup.user.PasswordHash(), false, true, setup.user.CreatedAt(), setup.user.LastLoginAt())
	require.NoError(t, err)
	require.NoError(t, setup.users.Save(context.Background(), admin))

	query, err := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	require.NoError(t, err)
	p, err := setup.handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"admin", "read"}, p.Scopes)
}

func TestExecuteRejectsNoCredentials(t *testing.T) {
	setup := newSetup(t)
	query, _ := resolveprincipal.NewQuery("", "", testTime.Add(time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsExpiredSession(t *testing.T) {
	setup := newSetup(t)
	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, setup.user.ID(), authenticationtest.UserAgent("ua"), authenticationtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, _ := resolveprincipal.NewQuery(validSession, "", testTime.Add(2*time.Hour))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsRevokedToken(t *testing.T) {
	setup := newSetup(t)
	secret, _ := apitokenvo.NewSecret(validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, _ := apitoken.NewAPIToken(secret, tenantID, setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, tok.Revoke(testTime.Add(time.Minute)))
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, _ := resolveprincipal.NewQuery("", validSecret, testTime.Add(2*time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsInactiveUser(t *testing.T) {
	setup := newSetup(t)
	require.NoError(t, setup.user.Deactivate(testTime.Add(time.Minute)))
	setup.user.ClearEvents()
	require.NoError(t, setup.users.Save(context.Background(), setup.user))

	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, setup.user.ID(), authenticationtest.UserAgent("ua"), authenticationtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, _ := resolveprincipal.NewQuery(validSession, "", testTime.Add(2*time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsMalformedCredentials(t *testing.T) {
	setup := newSetup(t)
	query, _ := resolveprincipal.NewQuery("not-a-token", "", testTime.Add(time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)

	query, _ = resolveprincipal.NewQuery("", "not-a-bearer", testTime.Add(time.Minute))
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteBearerTakesPrecedenceOverCookie(t *testing.T) {
	setup := newSetup(t)
	secret, _ := apitokenvo.NewSecret(validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, _ := apitoken.NewAPIToken(secret, tenantID, setup.user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, _ := resolveprincipal.NewQuery(validSession, validSecret, testTime.Add(time.Minute))
	p, err := setup.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.True(t, p.ViaAPIToken, "when both credentials are presented, bearer wins")
}

func TestExecuteRejectsBearerTokenNotFound(t *testing.T) {
	setup := newSetup(t)
	unknownSecret := "gav_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	query, _ := resolveprincipal.NewQuery("", unknownSecret, testTime.Add(time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsBearerTokenUserNotFound(t *testing.T) {
	setup := newSetup(t)
	secret, _ := apitokenvo.NewSecret(validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	orphanUserID := uservo.NewUserID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, orphanUserID, authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, setup.tokens.Save(context.Background(), tok))

	query, _ := resolveprincipal.NewQuery("", validSecret, testTime.Add(time.Minute))
	_, err = setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsCookieSessionNotFound(t *testing.T) {
	setup := newSetup(t)
	unknownCookie := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	query, _ := resolveprincipal.NewQuery(unknownCookie, "", testTime.Add(time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestExecuteRejectsCookieSessionUserNotFound(t *testing.T) {
	setup := newSetup(t)
	tok, _ := sessionvo.NewToken(validSession)
	orphanUserID := uservo.NewUserID(uuid.New())
	sess, _ := session.NewSession(tok, orphanUserID, authenticationtest.UserAgent("ua"), authenticationtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	query, _ := resolveprincipal.NewQuery(validSession, "", testTime.Add(time.Minute))
	_, err := setup.handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestNewQueryRejectsZeroTime(t *testing.T) {
	_, err := resolveprincipal.NewQuery("c", "b", time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, resolveprincipal.ErrInvalidQuery)
}
