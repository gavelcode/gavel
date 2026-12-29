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
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestPasswordOriginFinderSaysWhoSetThePassword(t *testing.T) {
	repo := memauth.NewPasswordCredentialRepository()
	settled := uservo.NewUserID(uuid.New())
	temporary := uservo.NewUserID(uuid.New())
	since := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	authenticationtest.Credential(t, repo, memauth.NewFakeHasher(), settled, "hunter22", false, since)
	authenticationtest.Credential(t, repo, memauth.NewFakeHasher(), temporary, "hunter22", true, since)
	finder := memauth.NewPasswordOriginFinder(repo)

	chosen, err := finder.PasswordOrigin(context.Background(), settled)
	require.NoError(t, err)
	given, err := finder.PasswordOrigin(context.Background(), temporary)
	require.NoError(t, err)

	assert.True(t, chosen.Equal(password.ChosenOrigin()))
	assert.True(t, given.Equal(password.TemporaryOrigin()))
}

func TestPasswordOriginFinderReportsAMissingCredential(t *testing.T) {
	_, err := memauth.NewPasswordOriginFinder(memauth.NewPasswordCredentialRepository()).PasswordOrigin(context.Background(), uservo.NewUserID(uuid.New()))

	assert.ErrorIs(t, err, passwordcredential.ErrNotFound)
}
