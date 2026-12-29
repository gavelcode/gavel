package appintegration_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/changepassword"
	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/issuetoken"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/application/changemember"
	tenantsuspend "github.com/usegavel/gavel/core/organization/application/tenant/suspend"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
)

var testTime = time.Date(2026, time.June, 16, 12, 0, 0, 0, time.UTC)

type authenticationFixture struct {
	tenants     *memorg.TenantRepository
	createUser  *createuser.Handler
	login       *login.Handler
	issueToken  *issuetoken.Handler
	revokeToken *revoketoken.Handler
	listTokens  *listmytokens.Handler
	changePw    *changepassword.Handler
	deactivate  *changemember.Handler
	resolve     *resolveprincipal.Handler
	suspend     *tenantsuspend.Handler
}

func newAuthenticationFixture(t *testing.T) authenticationFixture {
	t.Helper()

	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	sessions := memauth.NewSessionRepository()
	tokens := memauth.NewAPITokenRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := memauth.NewFakeHasher()
	secrets := memauth.NewFakeSecretGenerator()
	organization := authenticationtest.Members(tenants, users)

	return authenticationFixture{
		tenants:     tenants,
		createUser:  createuser.NewHandler(organization, unfinishedmember.NewFinder(organization), temporarypassword.NewGiver(organization, credentials, sessions, hasher)),
		login:       login.NewHandler(context.Background(), authenticationtest.Members(tenants, users), credentials, sessions, hasher, secrets, time.Now),
		issueToken:  issuetoken.NewHandler(authenticationtest.Members(tenants, users), credentials, tokens, secrets),
		revokeToken: revoketoken.NewHandler(tokens),
		listTokens:  listmytokens.NewHandler(memauth.NewAPITokenFinder(tokens)),
		changePw:    changepassword.NewHandler(credentials, sessions, hasher, time.Now, slog.New(slog.DiscardHandler)),
		deactivate:  changemember.NewHandler(users),
		resolve:     resolveprincipal.NewHandler(authenticationtest.Members(tenants, users), credentials, sessions, tokens, slog.New(slog.DiscardHandler)),
		suspend:     tenantsuspend.NewHandler(tenants),
	}
}

func mustCreateTenant(t *testing.T, fixture authenticationFixture) string {
	t.Helper()
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	name, err := tenantvo.NewDisplayName("Acme Corp")
	require.NoError(t, err)
	created, err := tenant.NewTenant(slug, name, testTime)
	require.NoError(t, err)
	require.NoError(t, fixture.tenants.Save(context.Background(), created))
	return created.ID().String()
}

func mustCreateUser(t *testing.T, f authenticationFixture, tenantID, email, password string) string {
	t.Helper()
	cmd, err := createuser.NewCommand(tenantID, email, "Test User", "admin", password, testTime)
	require.NoError(t, err)
	result, err := f.createUser.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result.UserID
}

func mustSettlePassword(t *testing.T, f authenticationFixture, userID, temporary string) {
	t.Helper()
	cmd, err := changepassword.NewCommand(userID, temporary, "settled-password", testTime)
	require.NoError(t, err)
	_, err = f.changePw.Execute(context.Background(), cmd)
	require.NoError(t, err)
}

func mustLogin(t *testing.T, f authenticationFixture, tenantSlug, email, password string) login.Result {
	t.Helper()
	cmd, err := login.NewCommand(tenantSlug, email, password, testTime, 24*time.Hour)
	require.NoError(t, err)
	result, err := f.login.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestAuthenticationLifecycle_CreateUserAndLogin(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	userID := mustCreateUser(t, fixture, tenantID, "alice@example.com", "password123")

	cmd, err := login.NewCommand("acme", "alice@example.com", "password123", testTime, 24*time.Hour)
	require.NoError(t, err)

	result, err := fixture.login.Execute(ctx, cmd)
	require.NoError(t, err)

	assert.Equal(t, userID, result.UserID)
	assert.Equal(t, tenantID, result.TenantID)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.NotEmpty(t, result.SessionToken)
	assert.Equal(t, testTime.Add(24*time.Hour), result.SessionExpiresAt)
}

func TestAuthenticationLifecycle_TokenIssueAndRevoke(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	userID := mustCreateUser(t, fixture, tenantID, "bob@example.com", "password123")
	mustSettlePassword(t, fixture, userID, "password123")

	issueCmd, err := issuetoken.NewCommand(userID, "ci-token", []string{"ingest"}, testTime, apitoken.NoDuration(), fullAsker())
	require.NoError(t, err)

	issueResult, err := fixture.issueToken.Execute(ctx, issueCmd)
	require.NoError(t, err)
	assert.NotEmpty(t, issueResult.TokenID)
	assert.NotEmpty(t, issueResult.PlainSecret)
	assert.Equal(t, userID, issueResult.UserID)
	assert.Equal(t, tenantID, issueResult.TenantID)

	listQuery, err := listmytokens.NewQuery(userID, testTime, 50, 0)
	require.NoError(t, err)

	listResult, err := fixture.listTokens.Execute(ctx, listQuery)
	require.NoError(t, err)
	require.Len(t, listResult.Tokens, 1)
	assert.Equal(t, issueResult.TokenID, listResult.Tokens[0].ID)
	assert.False(t, listResult.Tokens[0].IsRevoked)

	revokeCmd, err := revoketoken.NewCommand(issueResult.TokenID, userID, testTime)
	require.NoError(t, err)

	_, err = fixture.revokeToken.Execute(ctx, revokeCmd)
	require.NoError(t, err)

	listResult, err = fixture.listTokens.Execute(ctx, listQuery)
	require.NoError(t, err)
	require.Len(t, listResult.Tokens, 1)
	assert.True(t, listResult.Tokens[0].IsRevoked)
}

func TestAuthenticationLifecycle_ChangePassword(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	userID := mustCreateUser(t, fixture, tenantID, "carol@example.com", "oldpass123")

	_ = mustLogin(t, fixture, "acme", "carol@example.com", "oldpass123")

	changePwCmd, err := changepassword.NewCommand(userID, "oldpass123", "newpass456", testTime)
	require.NoError(t, err)

	_, err = fixture.changePw.Execute(ctx, changePwCmd)
	require.NoError(t, err)

	newLoginCmd, err := login.NewCommand("acme", "carol@example.com", "newpass456", testTime, 24*time.Hour)
	require.NoError(t, err)

	result, err := fixture.login.Execute(ctx, newLoginCmd)
	require.NoError(t, err)
	assert.Equal(t, userID, result.UserID)

	oldLoginCmd, err := login.NewCommand("acme", "carol@example.com", "oldpass123", testTime, 24*time.Hour)
	require.NoError(t, err)

	_, err = fixture.login.Execute(ctx, oldLoginCmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestAuthenticationLifecycle_DeactivateUser(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	_ = mustCreateUser(t, fixture, tenantID, "owner@example.com", "password123")
	userID := mustCreateUser(t, fixture, tenantID, "dave@example.com", "password123")

	_ = mustLogin(t, fixture, "acme", "dave@example.com", "password123")

	inactive := false
	deactivateCmd, err := changemember.NewCommand(tenantID, userID, nil, &inactive, testTime)
	require.NoError(t, err)

	_, err = fixture.deactivate.Execute(ctx, deactivateCmd)
	require.NoError(t, err)

	loginCmd, err := login.NewCommand("acme", "dave@example.com", "password123", testTime, 24*time.Hour)
	require.NoError(t, err)

	_, err = fixture.login.Execute(ctx, loginCmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestAuthenticationLifecycle_TenantSuspend(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	_ = mustCreateUser(t, fixture, tenantID, "eve@example.com", "password123")

	_ = mustLogin(t, fixture, "acme", "eve@example.com", "password123")

	suspendCmd, err := tenantsuspend.NewCommand("acme", testTime)
	require.NoError(t, err)

	_, err = fixture.suspend.Execute(ctx, suspendCmd)
	require.NoError(t, err)

	loginCmd, err := login.NewCommand("acme", "eve@example.com", "password123", testTime, 24*time.Hour)
	require.NoError(t, err)

	_, err = fixture.login.Execute(ctx, loginCmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestAuthenticationLifecycle_ResolvePrincipal_Session(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	userID := mustCreateUser(t, fixture, tenantID, "frank@example.com", "password123")

	loginResult := mustLogin(t, fixture, "acme", "frank@example.com", "password123")

	query, err := resolveprincipal.NewQuery(loginResult.SessionToken, "", testTime)
	require.NoError(t, err)

	principal, err := fixture.resolve.Execute(ctx, query)
	require.NoError(t, err)

	assert.Equal(t, userID, principal.UserID)
	assert.Equal(t, tenantID, principal.TenantID)
	assert.Equal(t, "frank@example.com", principal.Email)
	assert.Equal(t, "admin", principal.Role)
	assert.False(t, principal.ViaAPIToken)
	assert.Empty(t, principal.APITokenID)
}

func TestAuthenticationLifecycle_ResolvePrincipal_APIToken(t *testing.T) {
	fixture := newAuthenticationFixture(t)
	ctx := context.Background()

	tenantID := mustCreateTenant(t, fixture)
	userID := mustCreateUser(t, fixture, tenantID, "grace@example.com", "password123")
	mustSettlePassword(t, fixture, userID, "password123")

	issueCmd, err := issuetoken.NewCommand(userID, "deploy-token", []string{"ingest"}, testTime, apitoken.NoDuration(), fullAsker())
	require.NoError(t, err)

	issueResult, err := fixture.issueToken.Execute(ctx, issueCmd)
	require.NoError(t, err)

	query, err := resolveprincipal.NewQuery("", issueResult.PlainSecret, testTime)
	require.NoError(t, err)

	principal, err := fixture.resolve.Execute(ctx, query)
	require.NoError(t, err)

	assert.Equal(t, userID, principal.UserID)
	assert.Equal(t, tenantID, principal.TenantID)
	assert.Equal(t, "grace@example.com", principal.Email)
	assert.Equal(t, "admin", principal.Role)
	assert.True(t, principal.ViaAPIToken)
	assert.Equal(t, issueResult.TokenID, principal.APITokenID)
	assert.Contains(t, principal.Permissions, "submit_results")
}

func fullAsker() issuetoken.Asker {
	asker, err := issuetoken.NewAsker(uservo.RoleAdmin.Permissions().Strings(), time.Time{})
	if err != nil {
		panic(err)
	}
	return asker
}
