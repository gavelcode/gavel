package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestPasswordOriginFinderSaysWhoSetThePassword(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	settled := seedUser(t, database, tenant.ID(), "alice@example.com")
	temporary := seedUser(t, database, tenant.ID(), "bob@example.com")
	repo := pgauth.NewPasswordCredentialRepo(database)
	authenticationtest.Credential(t, repo, memauth.NewFakeHasher(), settled.ID(), "hunter22", false, testTime)
	authenticationtest.Credential(t, repo, memauth.NewFakeHasher(), temporary.ID(), "hunter22", true, testTime)
	finder := pgauth.NewPasswordOriginFinder(database)

	chosen, err := finder.PasswordOrigin(context.Background(), settled.ID())
	require.NoError(t, err)
	given, err := finder.PasswordOrigin(context.Background(), temporary.ID())
	require.NoError(t, err)

	assert.True(t, chosen.Equal(password.ChosenOrigin()))
	assert.True(t, given.Equal(password.TemporaryOrigin()))
}

func TestPasswordOriginFinderReportsAMissingCredential(t *testing.T) {
	database := setupDB(t)

	_, err := pgauth.NewPasswordOriginFinder(database).PasswordOrigin(context.Background(), uservo.NewUserID(uuid.New()))

	assert.ErrorIs(t, err, passwordcredential.ErrNotFound)
}
