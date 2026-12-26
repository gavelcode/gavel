package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func saveToken(t *testing.T, database *database.DB, tenantID tenantvo.TenantID, userID uservo.UserID, name string, createdAt, expiresAt time.Time) apitoken.APIToken {
	t.Helper()
	secret, err := apitokenvo.NewSecret("gav_" + uuid.NewString()[:8] + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	token, err := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, name), apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead}, createdAt, expiresAt)
	require.NoError(t, err)
	token.ClearEvents()
	repo := postgres.NewAPITokenRepo(database)
	require.NoError(t, repo.Save(context.Background(), token))
	stored, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	return stored
}

func TestAPITokenFinderListsNothingForAUserWithoutTokens(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	records, total, err := postgres.NewAPITokenFinder(database).ListOfUser(context.Background(), user.ID(), 50, 0)

	require.NoError(t, err)
	assert.Empty(t, records)
	assert.Zero(t, total)
}

func TestAPITokenFinderPagesWithoutRepeatsOrGapsWhenTokensShareCreatedAt(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	for i := 0; i < 5; i++ {
		saveToken(t, database, tenant.ID(), user.ID(), fmt.Sprintf("token-%d", i), testTime, time.Time{})
	}
	finder := postgres.NewAPITokenFinder(database)

	var sizes []int
	seen := map[string]bool{}
	for offset := 0; offset < 6; offset += 2 {
		records, total, err := finder.ListOfUser(context.Background(), user.ID(), 2, offset)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		sizes = append(sizes, len(records))
		for _, record := range records {
			assert.False(t, seen[record.ID], "repeated %s", record.ID)
			seen[record.ID] = true
		}
	}
	assert.Equal(t, []int{2, 2, 1}, sizes)
	assert.Len(t, seen, 5)
}

func TestAPITokenFinderListsNewestFirst(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	saveToken(t, database, tenant.ID(), user.ID(), "first", testTime, time.Time{})
	saveToken(t, database, tenant.ID(), user.ID(), "second", testTime.Add(time.Hour), time.Time{})

	records, _, err := postgres.NewAPITokenFinder(database).ListOfUser(context.Background(), user.ID(), 50, 0)

	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, "second", records[0].Name)
	assert.Equal(t, "first", records[1].Name)
}

func TestAPITokenFinderNeverShowsTheTokensOfAnotherUser(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	alice := seedUser(t, database, tenant.ID(), "alice@example.com")
	bob := seedUser(t, database, tenant.ID(), "bob@example.com")
	saveToken(t, database, tenant.ID(), alice.ID(), "alice-token", testTime, time.Time{})
	saveToken(t, database, tenant.ID(), bob.ID(), "bob-token", testTime, time.Time{})

	records, total, err := postgres.NewAPITokenFinder(database).ListOfUser(context.Background(), alice.ID(), 50, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, records, 1)
	assert.Equal(t, "alice-token", records[0].Name)
}

func TestAPITokenFinderReportsWhatIsStored(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	expiresAt := testTime.Add(30 * 24 * time.Hour)
	token := saveToken(t, database, tenant.ID(), user.ID(), "ci-bot", testTime, expiresAt)
	usedAt := testTime.Add(time.Minute)
	_, useErr := token.RecordUse(usedAt)
	require.NoError(t, useErr)
	require.NoError(t, token.Revoke(testTime.Add(2*time.Minute)))
	token.ClearEvents()
	require.NoError(t, postgres.NewAPITokenRepo(database).Save(context.Background(), token))
	perpetual := saveToken(t, database, tenant.ID(), user.ID(), "perpetual", testTime.Add(-time.Hour), time.Time{})

	records, _, err := postgres.NewAPITokenFinder(database).ListOfUser(context.Background(), user.ID(), 50, 0)

	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, token.ID().String(), records[0].ID)
	assert.Equal(t, "ci-bot", records[0].Name)
	assert.Equal(t, token.TokenPrefix(), records[0].Prefix)
	assert.Equal(t, []string{"ingest", "read"}, records[0].Scopes)
	assert.True(t, testTime.Equal(records[0].CreatedAt))
	assert.True(t, usedAt.Equal(records[0].LastUsedAt))
	assert.True(t, expiresAt.Equal(records[0].ExpiresAt))
	assert.True(t, records[0].Revoked)

	assert.Equal(t, perpetual.ID().String(), records[1].ID)
	assert.True(t, records[1].LastUsedAt.IsZero())
	assert.True(t, records[1].ExpiresAt.IsZero())
	assert.False(t, records[1].Revoked)
}

func TestAPITokenFinderReturnsErrorOnCorruptedScopesJSON(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	saveToken(t, database, tenant.ID(), user.ID(), "ci-bot", testTime, time.Time{})
	_, err := database.ExecContext(context.Background(),
		`UPDATE iam_api_tokens SET scopes = '"not-array"' WHERE user_id = ?`, user.ID().UUID())
	require.NoError(t, err)

	_, _, err = postgres.NewAPITokenFinder(database).ListOfUser(context.Background(), user.ID(), 50, 0)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal scopes")
}

func TestAPITokenFinderReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := postgres.NewAPITokenFinder(database).ListOfUser(ctx, uservo.NewUserID(uuid.New()), 50, 0)

	assert.Error(t, err)
}
