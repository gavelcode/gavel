package listmytokens_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func record(id string) listmytokens.TokenRecord {
	return listmytokens.TokenRecord{
		ID:        id,
		Name:      "ci-bot",
		Prefix:    "gav_AAAA",
		Scopes:    []string{"read", "ingest"},
		CreatedAt: testTime.Add(-time.Hour),
	}
}

func execute(t *testing.T, finder *fakeFinder, userID string, limit, offset int) (listmytokens.Result, error) {
	t.Helper()
	query, err := listmytokens.NewQuery(userID, testTime, limit, offset)
	require.NoError(t, err)
	result, err := listmytokens.NewHandler(finder).Execute(context.Background(), query)
	if err != nil {
		return listmytokens.Result{}, fmt.Errorf("execute the query: %w", err)
	}
	return result, nil
}

func TestNewHandlerPanicsOnNilFinder(t *testing.T) {
	assert.Panics(t, func() { listmytokens.NewHandler(nil) })
}

func TestExecutePassesTheUserTheLimitAndTheOffsetToTheFinder(t *testing.T) {
	finder := &fakeFinder{}
	userID := user.NewUserID(uuid.New())

	_, err := execute(t, finder, userID.String(), 25, 50)

	require.NoError(t, err)
	assert.Equal(t, userID, finder.userID)
	assert.Equal(t, 25, finder.limit)
	assert.Equal(t, 50, finder.offset)
}

func TestExecuteReturnsTheRecordsAndTheTotal(t *testing.T) {
	finder := &fakeFinder{records: []listmytokens.TokenRecord{record("t-1"), record("t-2")}, total: 7}

	res, err := execute(t, finder, uuid.NewString(), 2, 0)

	require.NoError(t, err)
	assert.Equal(t, 7, res.Total)
	require.Len(t, res.Tokens, 2)
	assert.Equal(t, "t-1", res.Tokens[0].ID)
	assert.Equal(t, "ci-bot", res.Tokens[0].Name)
	assert.Equal(t, "gav_AAAA", res.Tokens[0].Prefix)
	assert.Equal(t, []string{"read", "ingest"}, res.Tokens[0].Scopes)
	assert.Equal(t, testTime.Add(-time.Hour), res.Tokens[0].CreatedAt)
	assert.Nil(t, res.Tokens[0].LastUsedAt)
	assert.Nil(t, res.Tokens[0].ExpiresAt)
	assert.False(t, res.Tokens[0].IsRevoked)
	assert.False(t, res.Tokens[0].IsExpired)
}

func TestExecuteReturnsNoTokensForAnEmptyPage(t *testing.T) {
	res, err := execute(t, &fakeFinder{}, uuid.NewString(), 50, 0)

	require.NoError(t, err)
	assert.NotNil(t, res.Tokens)
	assert.Empty(t, res.Tokens)
	assert.Zero(t, res.Total)
}

func TestExecuteFillsLastUsedAtAndExpiresAtWhenSet(t *testing.T) {
	rec := record("t-1")
	rec.LastUsedAt = testTime.Add(-time.Minute)
	rec.ExpiresAt = testTime.Add(24 * time.Hour)

	res, err := execute(t, &fakeFinder{records: []listmytokens.TokenRecord{rec}, total: 1}, uuid.NewString(), 50, 0)

	require.NoError(t, err)
	require.NotNil(t, res.Tokens[0].LastUsedAt)
	assert.Equal(t, rec.LastUsedAt, *res.Tokens[0].LastUsedAt)
	require.NotNil(t, res.Tokens[0].ExpiresAt)
	assert.Equal(t, rec.ExpiresAt, *res.Tokens[0].ExpiresAt)
	assert.False(t, res.Tokens[0].IsExpired)
}

func TestExecuteFlagsExpiredAndRevokedTokens(t *testing.T) {
	expired := record("expired")
	expired.ExpiresAt = testTime
	revoked := record("revoked")
	revoked.Revoked = true
	live := record("live")
	live.ExpiresAt = testTime.Add(time.Second)

	res, err := execute(t, &fakeFinder{records: []listmytokens.TokenRecord{expired, revoked, live}, total: 3}, uuid.NewString(), 50, 0)

	require.NoError(t, err)
	assert.True(t, res.Tokens[0].IsExpired)
	assert.False(t, res.Tokens[0].IsRevoked)
	assert.False(t, res.Tokens[1].IsExpired, "a revoked token without an end has not passed it")
	assert.True(t, res.Tokens[1].IsRevoked)
	assert.False(t, res.Tokens[2].IsExpired)
}

func TestExecuteSaysWhichTokensHaveEnded(t *testing.T) {
	expired := record("expired")
	expired.ExpiresAt = testTime
	revoked := record("revoked")
	revoked.Revoked = true
	live := record("live")
	live.ExpiresAt = testTime.Add(time.Second)
	endless := record("endless")

	res, err := execute(t, &fakeFinder{records: []listmytokens.TokenRecord{expired, revoked, live, endless}, total: 4}, uuid.NewString(), 50, 0)

	require.NoError(t, err)
	assert.True(t, res.Tokens[0].HasEnded, "past its end")
	assert.True(t, res.Tokens[1].HasEnded, "revoked")
	assert.False(t, res.Tokens[2].HasEnded)
	assert.False(t, res.Tokens[3].HasEnded)
}

func TestExecuteSaysARevokedTokenPastItsEndIsBoth(t *testing.T) {
	both := record("both")
	both.Revoked = true
	both.ExpiresAt = testTime.Add(-time.Hour)

	res, err := execute(t, &fakeFinder{records: []listmytokens.TokenRecord{both}, total: 1}, uuid.NewString(), 50, 0)

	require.NoError(t, err)
	assert.True(t, res.Tokens[0].IsExpired)
	assert.True(t, res.Tokens[0].IsRevoked)
}

func TestExecuteSaysWhatItWasDoingWhenTheFinderFails(t *testing.T) {
	cause := errors.New("db broken")

	_, err := execute(t, &fakeFinder{err: cause}, uuid.NewString(), 50, 0)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "list the tokens of the user")
}

func TestNewQueryRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name   string
		userID string
		now    time.Time
		limit  int
		offset int
	}{
		{name: "empty user", userID: "", now: testTime, limit: 50},
		{name: "zero now", userID: uuid.NewString(), now: time.Time{}, limit: 50},
		{name: "zero limit", userID: uuid.NewString(), now: testTime, limit: 0},
		{name: "negative limit", userID: uuid.NewString(), now: testTime, limit: -1},
		{name: "negative offset", userID: uuid.NewString(), now: testTime, limit: 50, offset: -1},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := listmytokens.NewQuery(tcase.userID, tcase.now, tcase.limit, tcase.offset)
			assert.ErrorIs(t, err, listmytokens.ErrInvalidQuery)
		})
	}
}
