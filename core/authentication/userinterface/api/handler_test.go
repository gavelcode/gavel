package api_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/changepassword"
	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/issuetoken"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/application/logout"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	authenticationtest "github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	authapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

var fixedNow = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

const testTenantSlug = "test"

func nowFunc() time.Time { return fixedNow }

type testFixture struct {
	users    *memorg.UserRepository
	tenantOf tenant.Tenant
	handler  *authapi.Handler
	userID   string
	viewerID string
	tenantID string
}

func newTestFixture(t *testing.T) testFixture {
	t.Helper()
	return newTestFixtureOver(t, func(sessions repositories.SessionRepository) repositories.SessionRepository { return sessions })
}

func newTestFixtureOver(t *testing.T, sessionsOf func(repositories.SessionRepository) repositories.SessionRepository) testFixture {
	t.Helper()
	return newTestFixtureBuilt(t, sessionsOf, func(credentials repositories.PasswordCredentialRepository) repositories.PasswordCredentialRepository {
		return credentials
	})
}

func newTestFixtureBuilt(
	t *testing.T,
	sessionsOf func(repositories.SessionRepository) repositories.SessionRepository,
	givenCredentialsOf func(repositories.PasswordCredentialRepository) repositories.PasswordCredentialRepository,
) testFixture {
	t.Helper()

	tenantRepo := memorg.NewTenantRepository()
	userRepo := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	memorySessions := memauth.NewSessionRepository()
	sessionRepo := sessionsOf(memorySessions)
	tokenRepo := memauth.NewAPITokenRepository()
	hasher := memauth.NewFakeHasher()
	secretGen := memauth.NewFakeSecretGenerator()

	slug, err := tenantvo.NewSlug(testTenantSlug)
	require.NoError(t, err)
	testTenant, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Test Tenant"), fixedNow)
	require.NoError(t, err)
	require.NoError(t, tenantRepo.Save(context.Background(), testTenant))

	email, err := uservo.NewEmail("test@example.com")
	require.NoError(t, err)
	role, err := uservo.NewRole("admin")
	require.NoError(t, err)
	plain, err := password.NewPassword("password123")
	require.NoError(t, err)
	hash, err := hasher.Hash(context.Background(), plain)
	require.NoError(t, err)
	testUser, err := user.NewUser(testTenant.ID(), email, organizationtest.UserDisplayName(t, "Test User"), role, fixedNow)
	require.NoError(t, err)
	require.NoError(t, userRepo.Save(context.Background(), testUser))
	credential, err := passwordcredential.NewChosenPasswordCredential(testUser.ID(), hash, fixedNow)
	require.NoError(t, err)
	require.NoError(t, credentials.Save(context.Background(), credential))

	viewerEmail, err := uservo.NewEmail("reader@example.com")
	require.NoError(t, err)
	viewer, err := user.NewUser(testTenant.ID(), viewerEmail, organizationtest.UserDisplayName(t, "Viewer"), uservo.RoleViewer, fixedNow)
	require.NoError(t, err)
	require.NoError(t, userRepo.Save(context.Background(), viewer))
	viewerCredential, err := passwordcredential.NewChosenPasswordCredential(viewer.ID(), hash, fixedNow)
	require.NoError(t, err)
	require.NoError(t, credentials.Save(context.Background(), viewerCredential))

	handler := authapi.New(authapi.Deps{
		Login:          login.NewHandler(context.Background(), authenticationtest.Members(tenantRepo, userRepo), credentials, sessionRepo, hasher, secretGen, time.Now),
		Logout:         logout.NewHandler(sessionRepo),
		ChangePassword: changepassword.NewHandler(credentials, sessionRepo, hasher, time.Now, slog.New(slog.DiscardHandler)),
		IssueToken:     issuetoken.NewHandler(authenticationtest.Members(tenantRepo, userRepo), credentials, tokenRepo, secretGen),
		RevokeToken:    revoketoken.NewHandler(tokenRepo),
		ListMyTokens:   listmytokens.NewHandler(memauth.NewAPITokenFinder(tokenRepo)),
		CreateUser:     createuser.NewHandler(authenticationtest.Members(tenantRepo, userRepo), unfinishedmember.NewFinder(authenticationtest.Members(tenantRepo, userRepo)), temporarypassword.NewGiver(authenticationtest.Members(tenantRepo, userRepo), givenCredentialsOf(credentials), sessionRepo, hasher)),
		Cookie:         auth.SessionCookie{Name: "session"},
		SessionTTL:     24 * time.Hour,
		DefaultTenant:  testTenantSlug,
		Now:            nowFunc,
	})

	return testFixture{
		users:    userRepo,
		tenantOf: testTenant,
		handler:  handler,
		userID:   testUser.ID().String(),
		viewerID: viewer.ID().String(),
		tenantID: testTenant.ID().String(),
	}
}

func withPrincipal(ctx context.Context, userID, tenantID, role string) context.Context {
	held, err := uservo.NewRole(role)
	if err != nil {
		panic(err)
	}
	return auth.WithPrincipal(ctx, &auth.Principal{
		UserID:      userID,
		TenantID:    tenantID,
		Email:       "test@example.com",
		Role:        role,
		Permissions: held.Permissions().Strings(),
	})
}

func withTokenPrincipal(ctx context.Context, userID, tenantID, role string, scopes apitokenvo.Scopes, endsAt time.Time) context.Context {
	held, err := uservo.NewRole(role)
	if err != nil {
		panic(err)
	}
	return auth.WithPrincipal(ctx, &auth.Principal{
		UserID:         userID,
		TenantID:       tenantID,
		Email:          "test@example.com",
		Role:           role,
		ViaAPIToken:    true,
		Permissions:    scopes.Permit(held).Strings(),
		APITokenEndsAt: endsAt,
	})
}

func TestCreateSession_NilBodyReturns400(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{Body: nil})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateSession400JSONResponse)
	assert.True(t, ok, "expected 400, got %T", resp)
}

func TestCreateSession_InvalidCredentials(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("wrong@example.com"),
			Password: "wrong",
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateSession401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestCreateSession_AnEmptyTenantIsRefusedNamingTheField(t *testing.T) {
	fix := newTestFixture(t)
	empty := ""

	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("test@example.com"),
			Password: "password123",
			Tenant:   &empty,
		},
	})

	require.NoError(t, err)
	refused, ok := resp.(gen.CreateSession400JSONResponse)
	require.True(t, ok, "expected 400, got %T", resp)
	assert.Contains(t, refused.Title, "tenant")
}

func TestCreateSession_ValidCredentialsReturnsSuccess(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("test@example.com"),
			Password: "password123",
		},
	})

	require.NoError(t, err)
	_, is400 := resp.(gen.CreateSession400JSONResponse)
	_, is401 := resp.(gen.CreateSession401JSONResponse)
	assert.False(t, is400, "unexpected 400")
	assert.False(t, is401, "unexpected 401")
}

func TestGetMe_NoPrincipalReturns401(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.GetMe(context.Background(), gen.GetMeRequestObject{})

	require.NoError(t, err)
	_, ok := resp.(gen.GetMe401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestGetMe_WithPrincipalReturnsMe(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.GetMe(ctx, gen.GetMeRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetMe200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.Equal(t, "admin", string(jsonResp.Role))
	assert.Equal(t, "test@example.com", jsonResp.Email)
}

func TestDeleteCurrentSession_Returns204(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.DeleteCurrentSession(context.Background(), gen.DeleteCurrentSessionRequestObject{})

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestDeleteCurrentSessionRefusesAnAPITokenAndSaysHowToRevokeIt(t *testing.T) {
	fix := newTestFixture(t)
	ctx := auth.WithPrincipal(context.Background(), &auth.Principal{UserID: fix.userID, TenantID: fix.tenantID, ViaAPIToken: true})

	resp, err := fix.handler.DeleteCurrentSession(ctx, gen.DeleteCurrentSessionRequestObject{})

	require.NoError(t, err)
	refused, ok := resp.(gen.DeleteCurrentSession403JSONResponse)
	require.True(t, ok, "expected 403, got %T", resp)
	assert.Contains(t, refused.Title, "has no session")
	assert.Contains(t, refused.Title, "DELETE /me/tokens/{id}")
}

func TestChangeMyPassword_NoPrincipalReturns401(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.ChangeMyPassword(context.Background(), gen.ChangeMyPasswordRequestObject{
		Body: &gen.ChangeMyPasswordJSONRequestBody{CurrentPassword: "old", NewPassword: "new"},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.ChangeMyPassword401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestChangeMyPassword_NilBodyReturns400(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.ChangeMyPassword(ctx, gen.ChangeMyPasswordRequestObject{Body: nil})

	require.NoError(t, err)
	_, ok := resp.(gen.ChangeMyPassword400JSONResponse)
	assert.True(t, ok, "expected 400, got %T", resp)
}

func TestListMyTokens_NoPrincipalReturns401(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.ListMyTokens(context.Background(), gen.ListMyTokensRequestObject{})

	require.NoError(t, err)
	_, ok := resp.(gen.ListMyTokens401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestListMyTokens_WithPrincipalReturnsEmpty(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.ListMyTokens(ctx, gen.ListMyTokensRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListMyTokens200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.Empty(t, jsonResp.Items)
}

func TestCreateMyToken_NoPrincipalReturns401(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateMyToken(context.Background(), gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "test", Scopes: []gen.CreateTokenRequestScopes{"read"}},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateMyToken401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestCreateMyToken_NilBodyReturns400(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{Body: nil})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateMyToken400JSONResponse)
	assert.True(t, ok, "expected 400, got %T", resp)
}

func TestCreateMyToken_AdminScopeByNonAdminReturns403(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.viewerID, fix.tenantID, "viewer")

	resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "test", Scopes: []gen.CreateTokenRequestScopes{"admin"}},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateMyToken403JSONResponse)
	assert.True(t, ok, "expected 403, got %T", resp)
}

func TestCreateMyToken_SuccessReturns201(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "my-token", Scopes: []gen.CreateTokenRequestScopes{"read", "ingest"}},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.CreateMyToken201JSONResponse)
	require.True(t, ok, "expected 201, got %T", resp)
	assert.Equal(t, "my-token", jsonResp.Name)
	assert.NotEmpty(t, jsonResp.Token)
	assert.NotEmpty(t, jsonResp.Prefix)
	assert.ElementsMatch(t, []string{"read", "ingest"}, jsonResp.Scopes)
}

func TestCreateMyToken_ATokenWithOnlyTheAdminScopeCannotMintOneThatIngests(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withTokenPrincipal(context.Background(), fix.userID, fix.tenantID, "admin", apitokenvo.Scopes{apitokenvo.ScopeAdmin}, time.Time{})

	for _, scope := range []gen.CreateTokenRequestScopes{"ingest", "project_sync"} {
		resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
			Body: &gen.CreateTokenRequest{Name: "child", Scopes: []gen.CreateTokenRequestScopes{scope}},
		})

		require.NoError(t, err)
		refused, ok := resp.(gen.CreateMyToken403JSONResponse)
		require.True(t, ok, "%s: expected 403, got %T", scope, resp)
		assert.Equal(t, "this token cannot give the scope "+string(scope)+", because it does not have it", refused.Title)
	}
}

func TestCreateMyToken_ATokenThatEndsCannotMintOneThatLastsLongerOrNeverEnds(t *testing.T) {
	fix := newTestFixture(t)
	ends := fixedNow.Add(48 * time.Hour)
	ctx := withTokenPrincipal(context.Background(), fix.userID, fix.tenantID, "admin", apitokenvo.Scopes{apitokenvo.ScopeAdmin}, ends)
	tooLong, within := 30, 1

	for name, days := range map[string]*int{"never ends": nil, "ends later": &tooLong} {
		resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
			Body: &gen.CreateTokenRequest{Name: "child", Scopes: []gen.CreateTokenRequestScopes{"read"}, ExpiresInDays: days},
		})
		require.NoError(t, err)
		refused, ok := resp.(gen.CreateMyToken403JSONResponse)
		require.True(t, ok, "%s: expected 403, got %T", name, resp)
		assert.Contains(t, refused.Title, "a token cannot outlast the token that issues it: it must end by ")
		assert.NotContains(t, refused.Title, "within what the asker has")
	}
	resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "child", Scopes: []gen.CreateTokenRequestScopes{"read"}, ExpiresInDays: &within},
	})
	require.NoError(t, err)
	_, ok := resp.(gen.CreateMyToken201JSONResponse)
	assert.True(t, ok, "an earlier end is allowed, got %T", resp)
}

func TestCreateMyToken_WithExpiryReturns201(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")
	days := 30

	resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{
			Name:          "expiring",
			Scopes:        []gen.CreateTokenRequestScopes{"read"},
			ExpiresInDays: &days,
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateMyToken201JSONResponse)
	assert.True(t, ok, "expected 201, got %T", resp)
}

func TestCreateMyToken_RefusesADurationOutsideOneToThreeHundredSixtyFiveDays(t *testing.T) {
	for _, days := range []int{0, -1, 366, 100000} {
		fix := newTestFixture(t)
		ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")
		asked := days

		resp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
			Body: &gen.CreateTokenRequest{Name: "expiring", Scopes: []gen.CreateTokenRequestScopes{"read"}, ExpiresInDays: &asked},
		})

		require.NoError(t, err)
		_, ok := resp.(gen.CreateMyToken400JSONResponse)
		assert.True(t, ok, "%d days: expected 400, got %T", days, resp)
	}
}

func TestDeleteMyToken_NoPrincipalReturns401(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.DeleteMyToken(context.Background(), gen.DeleteMyTokenRequestObject{})

	require.NoError(t, err)
	_, ok := resp.(gen.DeleteMyToken401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestDeleteMyToken_NotFoundReturns404(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.DeleteMyToken(ctx, gen.DeleteMyTokenRequestObject{
		Id: uuid.MustParse("99999999-9999-9999-9999-999999999999"),
	})

	require.NoError(t, err)
	_, ok := resp.(gen.DeleteMyToken404JSONResponse)
	assert.True(t, ok, "expected 404, got %T", resp)
}

func TestDeleteMyToken_SuccessReturns204(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	createResp, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "to-delete", Scopes: []gen.CreateTokenRequestScopes{"read"}},
	})
	require.NoError(t, err)
	created, found := createResp.(gen.CreateMyToken201JSONResponse)
	require.True(t, found)

	resp, err := fix.handler.DeleteMyToken(ctx, gen.DeleteMyTokenRequestObject{Id: created.Id})

	require.NoError(t, err)
	_, found = resp.(gen.DeleteMyToken204Response)
	assert.True(t, found, "expected 204, got %T", resp)
}

func TestCreateUser_NoPrincipalReturns401(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateUser(context.Background(), gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{Email: openapi_types.Email("new@example.com"), DisplayName: "New", Password: "pass123"},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateUser401JSONResponse)
	assert.True(t, ok, "expected 401, got %T", resp)
}

func TestCreateUser_NilBodyReturns400(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{Body: nil})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateUser400JSONResponse)
	assert.True(t, ok, "expected 400, got %T", resp)
}

func TestCreateUser_SuccessReturns201(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{
			Email:       openapi_types.Email("newuser@example.com"),
			DisplayName: "New User",
			Password:    "securepass123",
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.CreateUser201JSONResponse)
	require.True(t, ok, "expected 201, got %T", resp)
	assert.Equal(t, "newuser@example.com", jsonResp.Email)
}

func TestCreateUser_DuplicateEmailReturns409(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{
			Email:       openapi_types.Email("test@example.com"),
			DisplayName: "Duplicate",
			Password:    "securepass123",
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateUser409JSONResponse)
	assert.True(t, ok, "expected 409, got %T", resp)
}

func TestCreateSession_WithCustomTenant(t *testing.T) {
	fix := newTestFixture(t)

	customTenant := testTenantSlug
	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("test@example.com"),
			Password: "password123",
			Tenant:   &customTenant,
		},
	})

	require.NoError(t, err)
	_, is400 := resp.(gen.CreateSession400JSONResponse)
	_, is401 := resp.(gen.CreateSession401JSONResponse)
	assert.False(t, is400, "unexpected 400")
	assert.False(t, is401, "unexpected 401")
}

func TestCreateSession_UnknownTenantReturns401(t *testing.T) {
	fix := newTestFixture(t)

	unknownTenant := "nonexistent"
	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("test@example.com"),
			Password: "password123",
			Tenant:   &unknownTenant,
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateSession401JSONResponse)
	assert.True(t, ok, "expected 401 for unknown tenant, got %T", resp)
}

func TestChangeMyPassword_SuccessReturns204(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.ChangeMyPassword(ctx, gen.ChangeMyPasswordRequestObject{
		Body: &gen.ChangeMyPasswordJSONRequestBody{
			CurrentPassword: "password123",
			NewPassword:     "newpassword456",
		},
	})

	require.NoError(t, err)
	_, is400 := resp.(gen.ChangeMyPassword400JSONResponse)
	_, is401 := resp.(gen.ChangeMyPassword401JSONResponse)
	assert.False(t, is400, "unexpected 400")
	assert.False(t, is401, "unexpected 401")
}

func TestChangeMyPassword_WrongCurrentPasswordReturns401(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.ChangeMyPassword(ctx, gen.ChangeMyPasswordRequestObject{
		Body: &gen.ChangeMyPasswordJSONRequestBody{
			CurrentPassword: "wrong-password",
			NewPassword:     "newpassword456",
		},
	})

	require.NoError(t, err)
	refused, ok := resp.(gen.ChangeMyPassword401JSONResponse)
	require.True(t, ok, "expected 401 for wrong password, got %T", resp)
	assert.Contains(t, refused.Title, "or too many attempts: try again in 15 minutes", "a locked credential does not claim the password was wrong")
}

func TestCreateUser_InvalidEmailReturns400(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{
			Email:       openapi_types.Email("not-an-email"),
			DisplayName: "Bad Email",
			Password:    "securepass123",
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateUser400JSONResponse)
	assert.True(t, ok, "expected 400 for invalid email, got %T", resp)
}

func TestCreateUser_AnEmptyRoleIsRefusedNamingTheField(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")
	role := gen.CreateUserRequestRole("")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{
			Email:       openapi_types.Email("empty-role@example.com"),
			DisplayName: "Empty Role",
			Password:    "securepass123",
			Role:        &role,
		},
	})

	require.NoError(t, err)
	refused, ok := resp.(gen.CreateUser400JSONResponse)
	require.True(t, ok, "expected 400, got %T", resp)
	assert.Contains(t, refused.Title, "role")
}

func TestCreateUser_WithExplicitRole(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	role := gen.CreateUserRequestRole("viewer")
	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{
			Email:       openapi_types.Email("viewer@example.com"),
			DisplayName: "Viewer User",
			Password:    "securepass123",
			Role:        &role,
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.CreateUser201JSONResponse)
	require.True(t, ok, "expected 201, got %T", resp)
	assert.Equal(t, "viewer@example.com", jsonResp.Email)
}

func TestDeleteMyToken_OfSomebodyElseReturns404(t *testing.T) {
	fix := newTestFixture(t)

	ctx1 := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")
	createResp, err := fix.handler.CreateMyToken(ctx1, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "owned", Scopes: []gen.CreateTokenRequestScopes{"read"}},
	})
	require.NoError(t, err)
	created, found := createResp.(gen.CreateMyToken201JSONResponse)
	require.True(t, found)

	otherUserID := "99999999-9999-9999-9999-999999999999"
	ctx2 := withPrincipal(context.Background(), otherUserID, fix.tenantID, "admin")
	resp, err := fix.handler.DeleteMyToken(ctx2, gen.DeleteMyTokenRequestObject{Id: created.Id})

	require.NoError(t, err)
	_, found = resp.(gen.DeleteMyToken404JSONResponse)
	assert.True(t, found, "expected 404 for the token of somebody else, got %T", resp)
}

func TestCreateSession_VisitSetsCookie(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("test@example.com"),
			Password: "password123",
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	require.NoError(t, resp.VisitCreateSessionResponse(rec))
	assert.Equal(t, http.StatusOK, rec.Code)
	cookies := rec.Result().Cookies()
	var found bool
	for _, cookie := range cookies {
		if cookie.Name == "session" {
			found = true
			assert.NotEmpty(t, cookie.Value)
		}
	}
	assert.True(t, found, "expected session cookie to be set")
}

func TestCreateSession_CookieEndsWhenTheSessionEnds(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.CreateSession(context.Background(), gen.CreateSessionRequestObject{
		Body: &gen.LoginRequest{
			Email:    openapi_types.Email("test@example.com"),
			Password: "password123",
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	require.NoError(t, resp.VisitCreateSessionResponse(rec))
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.True(t, fixedNow.Add(24*time.Hour).Equal(cookies[0].Expires), "cookie expires at %s", cookies[0].Expires)
}

func TestDeleteCurrentSession_VisitClearsCookie(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := fix.handler.DeleteCurrentSession(context.Background(), gen.DeleteCurrentSessionRequestObject{})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	require.NoError(t, resp.VisitDeleteCurrentSessionResponse(rec))
	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestChangeMyPassword_VisitClearsCookie(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.ChangeMyPassword(ctx, gen.ChangeMyPasswordRequestObject{
		Body: &gen.ChangeMyPasswordJSONRequestBody{
			CurrentPassword: "password123",
			NewPassword:     "newpassword456",
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	require.NoError(t, resp.VisitChangeMyPasswordResponse(rec))
	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestListMyTokens_AfterCreateReturnsToken(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	_, err := fix.handler.CreateMyToken(ctx, gen.CreateMyTokenRequestObject{
		Body: &gen.CreateTokenRequest{Name: "listed-token", Scopes: []gen.CreateTokenRequestScopes{"read"}},
	})
	require.NoError(t, err)

	resp, err := fix.handler.ListMyTokens(ctx, gen.ListMyTokensRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListMyTokens200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, "listed-token", jsonResp.Items[0].Name)
	assert.NotEmpty(t, jsonResp.Items[0].Prefix)
}

type failingSessions struct {
	repositories.SessionRepository
	err error
}

func (f failingSessions) ByTokenHash(context.Context, sessionvo.TokenHash) (session.Session, error) {
	return session.Session{}, f.err
}

func deleteCurrentSessionWith(t *testing.T, fix testFixture, cookie string) (gen.DeleteCurrentSessionResponseObject, error) {
	t.Helper()
	var resp gen.DeleteCurrentSessionResponseObject
	var err error
	req := httptest.NewRequestWithContext(context.Background(), http.MethodDelete, "/sessions/current", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	auth.ExposeRawRequest(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		resp, err = fix.handler.DeleteCurrentSession(r.Context(), gen.DeleteCurrentSessionRequestObject{})
	})).ServeHTTP(httptest.NewRecorder(), req)
	if err != nil {
		return resp, fmt.Errorf("delete current session: %w", err)
	}
	return resp, nil
}

const unknownSessionCookie = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestDeleteCurrentSessionAnswers204ForASessionThatNoLongerExists(t *testing.T) {
	fix := newTestFixture(t)

	resp, err := deleteCurrentSessionWith(t, fix, unknownSessionCookie)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestDeleteCurrentSessionReturnsTheErrorOfTheStore(t *testing.T) {
	storeDown := errors.New("connection refused")
	fix := newTestFixtureOver(t, func(sessions repositories.SessionRepository) repositories.SessionRepository {
		return failingSessions{SessionRepository: sessions, err: storeDown}
	})

	_, err := deleteCurrentSessionWith(t, fix, unknownSessionCookie)

	require.ErrorIs(t, err, storeDown)
}

type conflictingCredentials struct {
	repositories.PasswordCredentialRepository
	err error
}

func (c conflictingCredentials) Save(context.Context, passwordcredential.PasswordCredential) error {
	return c.err
}

func TestCreateUser_ACauseOfConflictThatIsNotTheEmailKeepsItsOwnText(t *testing.T) {
	other := failure.New("the organization is being closed", failure.Conflict)
	fix := newTestFixtureBuilt(t,
		func(sessions repositories.SessionRepository) repositories.SessionRepository { return sessions },
		func(credentials repositories.PasswordCredentialRepository) repositories.PasswordCredentialRepository {
			return conflictingCredentials{PasswordCredentialRepository: credentials, err: other}
		})
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{Email: openapi_types.Email("new@example.com"), DisplayName: "New", Password: "securepass123"},
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.CreateUser409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "the organization is being closed")
	assert.NotContains(t, conflict.Title, "email already exists")
}

func TestCreateUser_AMemberLeftWithoutAPasswordIsToldHowToCompleteIt(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")
	pendingEmail, err := uservo.NewEmail("pending@example.com")
	require.NoError(t, err)
	pending, err := user.NewPendingUser(fix.tenantOf.ID(), pendingEmail, organizationtest.UserDisplayName(t, "Pending"), uservo.RoleViewer, fixedNow)
	require.NoError(t, err)
	require.NoError(t, fix.users.Save(context.Background(), pending))

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{
		Body: &gen.CreateUserRequest{Email: openapi_types.Email("pending@example.com"), DisplayName: "Someone", Password: "securepass123"},
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.CreateUser409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "exists without a password")
	assert.Contains(t, conflict.Title, "viewer")
	assert.Contains(t, conflict.Title, "Pending")
}
