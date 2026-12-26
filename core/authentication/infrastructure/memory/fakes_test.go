package memory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
)

func TestFakeHasherRoundTrip(t *testing.T) {
	hasher := memauth.NewFakeHasher()
	hash, err := hasher.Hash(context.Background(), secret(t, "hunter22"))
	require.NoError(t, err)

	matched, err := hasher.Verify(context.Background(), "hunter22", hash)
	require.NoError(t, err)
	assert.True(t, matched)

	matched, err = hasher.Verify(context.Background(), "wrong", hash)
	require.NoError(t, err)
	assert.False(t, matched)
}

func TestFakeSecretGeneratorYieldsUniqueTokens(t *testing.T) {
	generator := memauth.NewFakeSecretGenerator()

	a, err := generator.NewSessionToken()
	require.NoError(t, err)
	b, err := generator.NewSessionToken()
	require.NoError(t, err)
	assert.NotEqual(t, a.Reveal(), b.Reveal())

	c, err := generator.NewAPITokenSecret()
	require.NoError(t, err)
	d, err := generator.NewAPITokenSecret()
	require.NoError(t, err)
	assert.NotEqual(t, c.Reveal(), d.Reveal())
}

func secret(t *testing.T, raw string) password.Password {
	t.Helper()
	p, err := password.NewPassword(raw)
	require.NoError(t, err)
	return p
}
