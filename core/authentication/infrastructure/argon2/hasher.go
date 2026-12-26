package argon2

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"

	xargon2 "golang.org/x/crypto/argon2"

	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

var (
	errInvalidHash      = errors.New("argon2: invalid hash format")
	errUnknownAlgorithm = errors.New("argon2: unknown algorithm")
)

type Hasher struct {
	cfg   Config
	rng   io.Reader
	slots chan struct{}
}

var _ services.PasswordHasher = (*Hasher)(nil)

func New(rng io.Reader) *Hasher { return NewWithConfig(rng, DefaultConfig()) }

func NewWithConfig(rng io.Reader, c Config) *Hasher {
	slots := c.Concurrency
	if slots <= 0 {
		slots = runtime.GOMAXPROCS(0)
	}
	return &Hasher{cfg: c, rng: rng, slots: make(chan struct{}, slots)}
}

func (h *Hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("argon2: wait for a free slot: %w", ctx.Err())
	}
}

func (h *Hasher) release() { <-h.slots }

func (h *Hasher) Hash(ctx context.Context, plain password.Password) (password.PasswordHash, error) {
	if err := h.acquire(ctx); err != nil {
		return password.PasswordHash{}, err
	}
	defer h.release()
	if h.cfg.SaltLen <= 0 || h.cfg.KeyLen == 0 {
		return password.PasswordHash{}, fmt.Errorf("argon2: invalid config")
	}
	salt := make([]byte, h.cfg.SaltLen)
	if _, err := io.ReadFull(h.rng, salt); err != nil {
		return password.PasswordHash{}, fmt.Errorf("argon2: read salt: %w", err)
	}
	key := xargon2.IDKey([]byte(plain.Reveal()), salt, h.cfg.Time, h.cfg.Memory, h.cfg.Threads, h.cfg.KeyLen)
	encoded := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		xargon2.Version, h.cfg.Memory, h.cfg.Time, h.cfg.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	hash, err := password.NewPasswordHash(encoded)
	if err != nil {
		return password.PasswordHash{}, fmt.Errorf("argon2: build hash: %w", err)
	}
	return hash, nil
}

const argon2HashParts = 6

func (h *Hasher) Verify(ctx context.Context, attempt string, hash password.PasswordHash) (bool, error) {
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()
	parts := strings.Split(hash.String(), "$")
	if len(parts) != argon2HashParts {
		return false, errInvalidHash
	}
	if parts[1] != "argon2id" {
		return false, errUnknownAlgorithm
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false, errInvalidHash
	}
	var memory, timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return false, errInvalidHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errInvalidHash
	}
	expectedKey, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errInvalidHash
	}
	gotKey := xargon2.IDKey([]byte(attempt), salt, timeCost, memory, threads, uint32(len(expectedKey)))
	return subtle.ConstantTimeCompare(expectedKey, gotKey) == 1, nil
}
