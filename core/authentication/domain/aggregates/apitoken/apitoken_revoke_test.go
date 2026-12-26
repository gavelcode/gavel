package apitoken_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestRevokingATokenAlreadyRevokedSaysSoWithAnErrorOfItsOwn(t *testing.T) {
	revokedAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	secret, err := apitokenvo.NewSecret("gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	token, err := apitoken.NewAPIToken(secret, tenant.NewTenantID(uuid.New()), uservo.NewUserID(uuid.New()),
		authenticationtest.APITokenName(t, "ci"), apitokenvo.Scopes{apitokenvo.ScopeRead}, revokedAt, time.Time{})
	require.NoError(t, err)
	require.NoError(t, token.Revoke(revokedAt))

	err = token.Revoke(revokedAt.Add(time.Minute))

	require.ErrorIs(t, err, apitokenvo.ErrAlreadyRevoked)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}
