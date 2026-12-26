package argon2_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
)

func TestHasherRoundTrip(t *testing.T) {
	hasher := argon2.NewWithConfig(rand.Reader, argon2.Config{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 16, SaltLen: 8})

	hash, err := hasher.Hash(context.Background(), secret(t, "hunter22"))
	require.NoError(t, err)
	assert.NotEmpty(t, hash.String())

	matched, err := hasher.Verify(context.Background(), "hunter22", hash)
	require.NoError(t, err)
	assert.True(t, matched)

	matched, err = hasher.Verify(context.Background(), "wrong", hash)
	require.NoError(t, err)
	assert.False(t, matched)
}

func TestHasherHashRejectsInvalidConfig(t *testing.T) {
	h := argon2.NewWithConfig(rand.Reader, argon2.Config{SaltLen: 0, KeyLen: 16, Time: 1, Memory: 8 * 1024, Threads: 1})

	_, err := h.Hash(context.Background(), secret(t, "password"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid config")
}

func TestHasherDifferentSaltsProduceDifferentHashes(t *testing.T) {
	hasher := argon2.NewWithConfig(rand.Reader, argon2.Config{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 16, SaltLen: 8})

	hashA, err := hasher.Hash(context.Background(), secret(t, "samepass"))
	require.NoError(t, err)
	hashB, err := hasher.Hash(context.Background(), secret(t, "samepass"))
	require.NoError(t, err)
	assert.NotEqual(t, hashA.String(), hashB.String(), "different salts must yield different hashes")

	ok, _ := hasher.Verify(context.Background(), "samepass", hashA)
	assert.True(t, ok)
	ok, _ = hasher.Verify(context.Background(), "samepass", hashB)
	assert.True(t, ok)
}

func TestHasherHashReturnsErrorOnReaderFailure(t *testing.T) {
	h := argon2.NewWithConfig(iotest.ErrReader(errors.New("rng broken")), argon2.Config{
		Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 16, SaltLen: 8,
	})

	_, err := h.Hash(context.Background(), secret(t, "password"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read salt")
}

func secret(t *testing.T, raw string) password.Password {
	t.Helper()
	value, err := password.NewPassword(raw)
	require.NoError(t, err)
	return value
}
