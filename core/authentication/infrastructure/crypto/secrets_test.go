package crypto_test

import (
	"crypto/rand"
	"errors"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/infrastructure/crypto"
)

func TestSecretGeneratorYieldsValidUniqueTokens(t *testing.T) {
	g := crypto.NewSecretGenerator(rand.Reader)

	a, err := g.NewSessionToken()
	require.NoError(t, err)
	b, err := g.NewSessionToken()
	require.NoError(t, err)
	assert.NotEqual(t, a.Reveal(), b.Reveal(), "session tokens must be unique across calls")
	assert.Equal(t, 43, len(a.Reveal()))
}

func TestSecretGeneratorGivesRandomTextWithoutAPrefix(t *testing.T) {
	g := crypto.NewSecretGenerator(rand.Reader)

	random, err := g.NewRandomSecret()

	require.NoError(t, err)
	assert.Len(t, random, 43)
	_, err = apitoken.NewSecretFromRandom(random)
	require.NoError(t, err)
}

func TestSecretGeneratorYieldsUniqueRandomSecrets(t *testing.T) {
	g := crypto.NewSecretGenerator(rand.Reader)

	a, err := g.NewRandomSecret()
	require.NoError(t, err)
	b, err := g.NewRandomSecret()
	require.NoError(t, err)
	assert.NotEqual(t, a, b, "random secrets must be unique across calls")
	assert.Equal(t, 43, len(a), "same 32-byte entropy as the other minted secrets")
}

func TestNewRandomSecretReturnsErrorOnReaderFailure(t *testing.T) {
	g := crypto.NewSecretGenerator(iotest.ErrReader(errors.New("rng broken")))

	_, err := g.NewRandomSecret()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read random bytes")
}

func TestNewSessionTokenReturnsErrorOnReaderFailure(t *testing.T) {
	g := crypto.NewSecretGenerator(iotest.ErrReader(errors.New("rng broken")))

	_, err := g.NewSessionToken()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read random bytes")
}
