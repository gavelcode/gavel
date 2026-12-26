package memory_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func saveToken(t *testing.T, repo *memauth.APITokenRepository, owner uservo.UserID, name string, createdAt time.Time) apitoken.APIToken {
	t.Helper()
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	token, err := apitoken.NewAPIToken(secret, tenantvo.NewTenantID(uuid.New()), owner, authenticationtest.APITokenName(t, name), apitokenvo.Scopes{apitokenvo.ScopeRead}, createdAt, time.Time{})
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), token))
	stored, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	return stored
}

func TestAPITokenFinderListsOnlyTheTokensOfTheUserNewestFirst(t *testing.T) {
	repo := memauth.NewAPITokenRepository()
	finder := memauth.NewAPITokenFinder(repo)
	owner := uservo.NewUserID(uuid.New())
	saveToken(t, repo, owner, "oldest", testTime)
	saveToken(t, repo, owner, "newest", testTime.Add(2*time.Minute))
	saveToken(t, repo, owner, "middle", testTime.Add(time.Minute))
	saveToken(t, repo, uservo.NewUserID(uuid.New()), "someone-else", testTime.Add(time.Hour))

	records, total, err := finder.ListOfUser(context.Background(), owner, 50, 0)

	require.NoError(t, err)
	assert.Equal(t, 3, total)
	require.Len(t, records, 3)
	assert.Equal(t, []string{"newest", "middle", "oldest"}, []string{records[0].Name, records[1].Name, records[2].Name})
}

func TestAPITokenFinderPagesWithoutRepeatsOrGapsWhenTokensShareCreatedAt(t *testing.T) {
	repo := memauth.NewAPITokenRepository()
	finder := memauth.NewAPITokenFinder(repo)
	owner := uservo.NewUserID(uuid.New())
	for i := 0; i < 5; i++ {
		saveToken(t, repo, owner, fmt.Sprintf("token-%d", i), testTime)
	}

	seen := map[string]bool{}
	for offset := 0; offset < 6; offset += 2 {
		records, total, err := finder.ListOfUser(context.Background(), owner, 2, offset)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		for _, record := range records {
			assert.False(t, seen[record.ID], "repeated %s", record.ID)
			seen[record.ID] = true
		}
	}
	assert.Len(t, seen, 5)
}

func TestAPITokenFinderReturnsNothingPastTheEnd(t *testing.T) {
	repo := memauth.NewAPITokenRepository()
	owner := uservo.NewUserID(uuid.New())
	saveToken(t, repo, owner, "only", testTime)

	records, total, err := memauth.NewAPITokenFinder(repo).ListOfUser(context.Background(), owner, 10, 5)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Empty(t, records)
}

func TestAPITokenFinderReportsWhatIsStored(t *testing.T) {
	repo := memauth.NewAPITokenRepository()
	owner := uservo.NewUserID(uuid.New())
	token := saveToken(t, repo, owner, "ci-bot", testTime)
	_, useErr := token.RecordUse(testTime.Add(time.Minute))
	require.NoError(t, useErr)
	require.NoError(t, token.Revoke(testTime.Add(2*time.Minute)))
	require.NoError(t, repo.Save(context.Background(), token))

	records, _, err := memauth.NewAPITokenFinder(repo).ListOfUser(context.Background(), owner, 10, 0)

	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, listmytokens.TokenRecord{
		ID:         token.ID().String(),
		Name:       "ci-bot",
		Prefix:     token.TokenPrefix(),
		Scopes:     []string{"read"},
		CreatedAt:  testTime,
		LastUsedAt: testTime.Add(time.Minute),
		Revoked:    true,
	}, records[0])
}

func TestAPITokenRepositoryRefusesAStaleVersionSoAUseNeverBringsBackARevokedToken(t *testing.T) {
	repo := memauth.NewAPITokenRepository()
	token := saveToken(t, repo, uservo.NewUserID(uuid.New()), "ci-bot", testTime)
	using := token
	revoking := token
	require.NoError(t, revoking.Revoke(testTime.Add(time.Minute)))
	require.NoError(t, repo.Save(context.Background(), revoking))

	_, err := using.RecordUse(testTime.Add(2 * time.Minute))
	require.NoError(t, err)
	err = repo.Save(context.Background(), using)

	require.ErrorIs(t, err, apitoken.ErrConcurrentUpdate)
	stored, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, stored.IsRevoked())
}
