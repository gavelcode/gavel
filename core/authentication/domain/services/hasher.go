package services

import (
	"context"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

type PasswordHasher interface {
	Hash(ctx context.Context, plain password.Password) (password.PasswordHash, error)
	Verify(ctx context.Context, attempt string, hash password.PasswordHash) (bool, error)
}
