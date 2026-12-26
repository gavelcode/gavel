package revoketoken

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var internalTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestNewHandlerPanicsOnNilTokens(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(nil)
	})
}

func TestExecuteReturnsErrorOnTokenSaveFailure(t *testing.T) {
	userID := user.NewUserID(uuid.New())
	tok := seedInternalToken(t, userID)
	repo := &stubTokenRepo{token: tok, saveErr: errors.New("save broken")}
	handler := NewHandler(repo)

	cmd := Command{tokenID: tok.ID(), callerUserID: userID, occurredAt: internalTestTime.Add(time.Minute)}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save token")
}

func seedInternalToken(t *testing.T, userID user.UserID) apitoken.APIToken {
	t.Helper()
	secret := authenticationtest.APITokenSecret(t, "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, internalTestTime, internalTestTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	return tok
}

type stubTokenRepo struct {
	token   apitoken.APIToken
	saveErr error
}

func (r *stubTokenRepo) Save(_ context.Context, _ apitoken.APIToken) error { return r.saveErr }
func (r *stubTokenRepo) ByID(_ context.Context, _ apitokenvo.APITokenID) (apitoken.APIToken, error) {
	return r.token, nil
}
func (r *stubTokenRepo) ByTokenHash(_ context.Context, _ apitokenvo.SecretHash) (apitoken.APIToken, error) {
	return r.token, nil
}
