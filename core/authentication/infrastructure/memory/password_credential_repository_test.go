package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestPasswordCredentialRepositoryAdvancesTheVersionAndRefusesAStaleOne(t *testing.T) {
	repo := memauth.NewPasswordCredentialRepository()
	userID := uservo.NewUserID(uuid.New())
	createdAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	authenticationtest.Credential(t, repo, memauth.NewFakeHasher(), userID, "hunter22", false, createdAt)
	first, err := repo.ByUserID(context.Background(), userID)
	require.NoError(t, err)
	second, err := repo.ByUserID(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, 1, first.Version())

	require.NoError(t, first.RecordAttempt(createdAt.Add(time.Minute)))
	require.NoError(t, repo.Save(context.Background(), first))
	require.NoError(t, second.RecordAttempt(createdAt.Add(2*time.Minute)))

	require.ErrorIs(t, repo.Save(context.Background(), second), passwordcredential.ErrConcurrentUpdate)
	got, err := repo.ByUserID(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, 2, got.Version())
}

func TestPasswordCredentialRepositoryReportsAMissingCredential(t *testing.T) {
	_, err := memauth.NewPasswordCredentialRepository().ByUserID(context.Background(), uservo.NewUserID(uuid.New()))

	assert.ErrorIs(t, err, passwordcredential.ErrNotFound)
}
