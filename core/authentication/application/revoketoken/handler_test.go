package revoketoken_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	userA    = user.NewUserID(uuid.New())
	userB    = user.NewUserID(uuid.New())
)

const validSecret = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func seedToken(t *testing.T, tokens *memauth.APITokenRepository, userID user.UserID) apitoken.APIToken {
	t.Helper()
	secret := authenticationtest.APITokenSecret(t, validSecret)
	tenantID := tenant.NewTenantID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	tok, err := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	tok.ClearEvents()
	require.NoError(t, tokens.Save(context.Background(), tok))
	return tok
}

func TestExecuteRevokesOwnToken(t *testing.T) {
	tokens := memauth.NewAPITokenRepository()
	tok := seedToken(t, tokens, userA)

	cmd, err := revoketoken.NewCommand(tok.ID().String(), userA.String(), testTime.Add(time.Minute))
	require.NoError(t, err)

	result, err := revoketoken.NewHandler(tokens).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, tok.ID().String(), result.TokenID)
	require.Len(t, result.Events, 1)
	assert.Equal(t, apitoken.EventNameRevoked, result.Events[0].Name)

	got, err := tokens.ByID(context.Background(), tok.ID())
	require.NoError(t, err)
	assert.True(t, got.IsRevoked())
}

func TestExecuteRejectsForeignToken(t *testing.T) {
	tokens := memauth.NewAPITokenRepository()
	tok := seedToken(t, tokens, userA)

	cmd, err := revoketoken.NewCommand(tok.ID().String(), userB.String(), testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = revoketoken.NewHandler(tokens).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, revoketoken.ErrTokenOfSomebodyElse)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteRejectsMissingToken(t *testing.T) {
	tokens := memauth.NewAPITokenRepository()
	cmd, err := revoketoken.NewCommand(uuid.NewString(), userA.String(), testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = revoketoken.NewHandler(tokens).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, apitoken.ErrNotFound)
}

func TestExecuteRejectsDoubleRevoke(t *testing.T) {
	tokens := memauth.NewAPITokenRepository()
	tok := seedToken(t, tokens, userA)

	cmd, err := revoketoken.NewCommand(tok.ID().String(), userA.String(), testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = revoketoken.NewHandler(tokens).Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = revoketoken.NewHandler(tokens).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := revoketoken.NewCommand("", userA.String(), testTime)
	require.Error(t, err)
	require.ErrorIs(t, err, revoketoken.ErrInvalidCommand)

	_, err = revoketoken.NewCommand(uuid.NewString(), "", testTime)
	require.Error(t, err)
	require.ErrorIs(t, err, revoketoken.ErrInvalidCommand)

	_, err = revoketoken.NewCommand(uuid.NewString(), userA.String(), time.Time{})
	require.Error(t, err)
	require.ErrorIs(t, err, revoketoken.ErrInvalidCommand)
}

type usedBeforeTheRevocationIsSaved struct {
	*memauth.APITokenRepository
	rival func()
}

func (r *usedBeforeTheRevocationIsSaved) Save(ctx context.Context, token apitoken.APIToken) error {
	if r.rival != nil {
		rival := r.rival
		r.rival = nil
		rival()
	}
	if err := r.APITokenRepository.Save(ctx, token); err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	return nil
}

func TestARevocationIsNotLostBecauseTheUseOfTheTokenWasSavedAtTheSameMoment(t *testing.T) {
	tokens := memauth.NewAPITokenRepository()
	seeded := seedToken(t, tokens, userA)
	racing := &usedBeforeTheRevocationIsSaved{APITokenRepository: tokens}
	racing.rival = func() {
		stored, err := tokens.ByID(context.Background(), seeded.ID())
		require.NoError(t, err)
		_, err = stored.RecordUse(testTime.Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, tokens.Save(context.Background(), stored))
	}
	cmd, err := revoketoken.NewCommand(seeded.ID().String(), userA.String(), testTime.Add(2*time.Minute))
	require.NoError(t, err)

	_, err = revoketoken.NewHandler(racing).Execute(context.Background(), cmd)

	require.NoError(t, err)
	stored, err := tokens.ByID(context.Background(), seeded.ID())
	require.NoError(t, err)
	assert.True(t, stored.IsRevoked())
}
