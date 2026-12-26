package memory

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

const fakeHashPrefix = "$argon2id$v=19$m=65536,t=3,p=4$dGVzdHNhbHRzYWx0c2FsdA$"

type FakeHasher struct{}

var _ services.PasswordHasher = (*FakeHasher)(nil)

func NewFakeHasher() *FakeHasher { return &FakeHasher{} }

func (h *FakeHasher) Hash(_ context.Context, plain password.Password) (password.PasswordHash, error) {
	encoded := base64.RawStdEncoding.EncodeToString([]byte(plain.Reveal()))
	hash, err := password.NewPasswordHash(fakeHashPrefix + encoded)
	if err != nil {
		return password.PasswordHash{}, fmt.Errorf("fake hasher: %w", err)
	}
	return hash, nil
}

const argon2HashParts = 6

func (h *FakeHasher) Verify(_ context.Context, attempt string, hash password.PasswordHash) (bool, error) {
	parts := strings.Split(hash.String(), "$")
	if len(parts) != argon2HashParts {
		return false, errors.New("fake hasher: malformed hash")
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("fake hasher: %w", err)
	}
	return string(expected) == attempt, nil
}
