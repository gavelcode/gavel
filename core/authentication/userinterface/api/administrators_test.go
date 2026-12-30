package api_test

import (
	"context"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

var everyScope = apitokenvo.Scopes{apitokenvo.ScopeRead, apitokenvo.ScopeIngest, apitokenvo.ScopeProjectSync, apitokenvo.ScopeAdmin}

func TestCreateUser_ATokenCannotMakeAnAdministratorAndSaysToSignIn(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withTokenPrincipal(context.Background(), fix.userID, fix.tenantID, "admin", everyScope, fixedNow.Add(24*time.Hour))
	role := gen.CreateUserRequestRole("admin")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{Body: &gen.CreateUserRequest{
		Email: openapi_types.Email("boss@example.com"), DisplayName: "Boss", Password: "securepass123", Role: &role,
	}})

	require.NoError(t, err)
	refused, ok := resp.(gen.CreateUser403JSONResponse)
	require.True(t, ok, "expected 403, got %T", resp)
	assert.Equal(t, int32(403), refused.Status)
	require.NotNil(t, refused.Detail)
	assert.Contains(t, *refused.Detail, "token")
	assert.Contains(t, *refused.Detail, "sign in")
	require.NotNil(t, refused.MissingPermission)
	assert.True(t, *refused.MissingPermission)
}

func TestCreateUser_ATokenStillAddsAViewer(t *testing.T) {
	fix := newTestFixture(t)
	ctx := withTokenPrincipal(context.Background(), fix.userID, fix.tenantID, "admin", everyScope, fixedNow.Add(24*time.Hour))
	role := gen.CreateUserRequestRole("viewer")

	resp, err := fix.handler.CreateUser(ctx, gen.CreateUserRequestObject{Body: &gen.CreateUserRequest{
		Email: openapi_types.Email("viewer2@example.com"), DisplayName: "Viewer", Password: "securepass123", Role: &role,
	}})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateUser201JSONResponse)
	assert.True(t, ok, "expected 201, got %T", resp)
}

func TestSetUserPassword_ATokenCannotGiveAPasswordToAnAdministrator(t *testing.T) {
	fix := newTestFixture(t)
	session := withPrincipal(context.Background(), fix.userID, fix.tenantID, "admin")
	role := gen.CreateUserRequestRole("admin")
	created, err := fix.handler.CreateUser(session, gen.CreateUserRequestObject{Body: &gen.CreateUserRequest{
		Email: openapi_types.Email("second@example.com"), DisplayName: "Second", Password: "securepass123", Role: &role,
	}})
	require.NoError(t, err)
	second, ok := created.(gen.CreateUser201JSONResponse)
	require.True(t, ok, "expected 201, got %T", created)
	token := withTokenPrincipal(context.Background(), fix.userID, fix.tenantID, "admin", everyScope, fixedNow.Add(24*time.Hour))

	refusedByToken, err := fix.handler.SetUserPassword(token, gen.SetUserPasswordRequestObject{Id: second.Id, Body: &gen.TemporaryPasswordRequest{Password: "replaced-pass-123"}})
	require.NoError(t, err)
	allowedBySession, err := fix.handler.SetUserPassword(session, gen.SetUserPasswordRequestObject{Id: second.Id, Body: &gen.TemporaryPasswordRequest{Password: "replaced-pass-123"}})
	require.NoError(t, err)

	refused, ok := refusedByToken.(gen.SetUserPassword403JSONResponse)
	require.True(t, ok, "expected 403, got %T", refusedByToken)
	require.NotNil(t, refused.Detail)
	assert.Contains(t, *refused.Detail, "sign in")
	_, ok = allowedBySession.(gen.SetUserPassword204Response)
	assert.True(t, ok, "expected 204, got %T", allowedBySession)
}
