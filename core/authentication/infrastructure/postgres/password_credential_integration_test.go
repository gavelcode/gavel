package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
)

func TestPasswordCredentialRepoRoundTripsAndAdvancesTheVersion(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewPasswordCredentialRepo(database)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "alice@example.com")
	hasher := memauth.NewFakeHasher()

	saved := authenticationtest.Credential(t, repo, hasher, member.ID(), "hunter22", true, testTime)

	assert.Equal(t, 1, saved.Version())
	assert.True(t, saved.MustChange())
	assert.True(t, testTime.Equal(saved.ChangedAt()))
	assert.True(t, saved.LastFailureAt().IsZero())

	require.NoError(t, saved.RecordFailure(testTime.Add(time.Minute)))
	require.NoError(t, repo.Save(context.Background(), saved))
	got, err := repo.ByUserID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, got.Version())
	assert.Equal(t, 1, got.FailedAttempts())
	assert.True(t, testTime.Add(time.Minute).Equal(got.LastFailureAt()))
}

func TestPasswordCredentialRepoRefusesAStaleVersion(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewPasswordCredentialRepo(database)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "alice@example.com")
	authenticationtest.Credential(t, repo, memauth.NewFakeHasher(), member.ID(), "hunter22", false, testTime)
	first, err := repo.ByUserID(context.Background(), member.ID())
	require.NoError(t, err)
	second, err := repo.ByUserID(context.Background(), member.ID())
	require.NoError(t, err)

	require.NoError(t, first.RecordFailure(testTime.Add(time.Minute)))
	require.NoError(t, repo.Save(context.Background(), first))
	require.NoError(t, second.RecordFailure(testTime.Add(2*time.Minute)))
	err = repo.Save(context.Background(), second)

	assert.ErrorIs(t, err, passwordcredential.ErrConcurrentUpdate)
}

func TestPasswordCredentialRepoSavingTheSameNewCredentialTwiceIsAConflict(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewPasswordCredentialRepo(database)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "alice@example.com")
	hasher := memauth.NewFakeHasher()
	authenticationtest.Credential(t, repo, hasher, member.ID(), "hunter22", false, testTime)
	hash, err := hasher.Hash(context.Background(), authenticationtest.Password(t, "another-pass"))
	require.NoError(t, err)
	again, err := passwordcredential.NewPasswordCredential(member.ID(), hash, false, testTime)
	require.NoError(t, err)

	err = repo.Save(context.Background(), again)

	assert.ErrorIs(t, err, passwordcredential.ErrConcurrentUpdate)
}

func TestPasswordCredentialRepoReportsAMissingCredential(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewPasswordCredentialRepo(database)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "alice@example.com")

	_, err := repo.ByUserID(context.Background(), member.ID())

	assert.ErrorIs(t, err, passwordcredential.ErrNotFound)
}
