package password

import (
	"encoding/base64"
	"fmt"
	"strings"
)

const (
	argon2idPrefix = "$argon2id$"
	hashParts      = 6
)

type PasswordHash struct {
	value string
}

func NewPasswordHash(encoded string) (PasswordHash, error) {
	if strings.TrimSpace(encoded) == "" {
		return PasswordHash{}, fmt.Errorf("%w: password hash must not be empty", ErrInvalid)
	}
	if !strings.HasPrefix(encoded, argon2idPrefix) {
		return PasswordHash{}, fmt.Errorf("%w: password hash must be argon2id-encoded", ErrInvalid)
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != hashParts {
		return PasswordHash{}, fmt.Errorf("%w: password hash must have %d '$'-separated segments", ErrInvalid, hashParts-1)
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return PasswordHash{}, fmt.Errorf("%w: password hash has no readable version", ErrInvalid)
	}
	var memory, timeCost, threads uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return PasswordHash{}, fmt.Errorf("%w: password hash has no readable parameters", ErrInvalid)
	}
	if memory == 0 || timeCost == 0 || threads == 0 || threads > 255 {
		return PasswordHash{}, fmt.Errorf("%w: password hash parameters must be positive", ErrInvalid)
	}
	if salt, err := base64.RawStdEncoding.DecodeString(parts[4]); err != nil || len(salt) == 0 {
		return PasswordHash{}, fmt.Errorf("%w: password hash must carry a salt", ErrInvalid)
	}
	if key, err := base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(key) == 0 {
		return PasswordHash{}, fmt.Errorf("%w: password hash must carry a key", ErrInvalid)
	}
	return PasswordHash{value: encoded}, nil
}

func (h PasswordHash) String() string { return h.value }

func (h PasswordHash) Equal(other PasswordHash) bool { return h.value == other.value }

func (h PasswordHash) IsZero() bool { return h.value == "" }
