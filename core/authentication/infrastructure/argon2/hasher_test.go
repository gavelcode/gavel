package argon2_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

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

	ok, err := hasher.Verify(context.Background(), "samepass", hashA)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = hasher.Verify(context.Background(), "samepass", hashB)
	require.NoError(t, err)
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

type gatedReader struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (g *gatedReader) Read(p []byte) (int, error) {
	g.once.Do(func() { close(g.entered) })
	<-g.release
	n, err := rand.Read(p)
	if err != nil {
		return n, fmt.Errorf("gated reader: %w", err)
	}
	return n, nil
}

func TestHashingWaitsForAFreeSlotAndStopsWaitingWhenTheRequestEnds(t *testing.T) {
	config := argon2.Config{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 16, SaltLen: 8, Concurrency: 1}
	known, err := argon2.NewWithConfig(rand.Reader, config).Hash(context.Background(), secret(t, "hunter22"))
	require.NoError(t, err)
	gate := &gatedReader{entered: make(chan struct{}), release: make(chan struct{})}
	hasher := argon2.NewWithConfig(gate, config)
	holder := make(chan error, 1)
	go func() {
		_, hashErr := hasher.Hash(context.Background(), secret(t, "holder-pass"))
		holder <- hashErr
	}()
	<-gate.entered

	waiting, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, verifyErr := hasher.Verify(waiting, "hunter22", known)
	_, hashErr := hasher.Hash(waiting, secret(t, "waiting-pass"))

	require.ErrorIs(t, verifyErr, context.DeadlineExceeded)
	require.ErrorIs(t, hashErr, context.DeadlineExceeded)

	close(gate.release)
	require.NoError(t, <-holder)
	matched, err := hasher.Verify(context.Background(), "hunter22", known)
	require.NoError(t, err)
	assert.True(t, matched, "the slot is free again")
}

func TestNoMoreHashesRunAtOnceThanTheConcurrencyAllows(t *testing.T) {
	config := argon2.Config{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 16, SaltLen: 8, Concurrency: 2}
	var running, peak atomic.Int32
	counting := readerFunc(func(buf []byte) (int, error) {
		now := running.Add(1)
		for {
			seen := peak.Load()
			if now <= seen || peak.CompareAndSwap(seen, now) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		running.Add(-1)
		return rand.Read(buf)
	})
	hasher := argon2.NewWithConfig(counting, config)
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := hasher.Hash(context.Background(), secret(t, "hunter22"))
			assert.NoError(t, err)
		}()
	}
	group.Wait()

	assert.LessOrEqual(t, int(peak.Load()), 2)
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }
