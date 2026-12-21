package listmytokens_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/application/listmytokens"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/iam/iamtest"
	memiam "github.com/usegavel/gavel/core/iam/infrastructure/memory"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

const validSecret = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestExecuteReturnsUserTokens(t *testing.T) {
	tokens := memiam.NewAPITokenRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	userID := user.NewUserID(uuid.New())
	secret, _ := apitokenvo.NewSecret(validSecret)

	tok, err := apitoken.NewAPIToken(secret, tenantID, userID, iamtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, tokens.Save(context.Background(), tok))

	q, err := listmytokens.NewQuery(userID.String(), testTime.Add(10*time.Minute))
	require.NoError(t, err)
	res, err := listmytokens.NewHandler(tokens).Execute(context.Background(), q)
	require.NoError(t, err)
	require.Len(t, res.Tokens, 1)
	s := res.Tokens[0]
	assert.Equal(t, tok.ID().String(), s.ID)
	assert.Equal(t, "ci-bot", s.Name)
	assert.Equal(t, []string{"read"}, s.Scopes)
	assert.False(t, s.IsRevoked)
	assert.False(t, s.IsExpired)
}

func TestNewQueryRejectsInvalidInputs(t *testing.T) {
	_, err := listmytokens.NewQuery("", testTime)
	require.Error(t, err)
	assert.ErrorIs(t, err, listmytokens.ErrInvalidQuery)

	_, err = listmytokens.NewQuery("u-1", time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, listmytokens.ErrInvalidQuery)
}
