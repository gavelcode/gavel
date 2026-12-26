package services

import "github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"

type PasswordHasher interface {
	Hash(plain password.Password) (password.PasswordHash, error)
	Verify(attempt string, hash password.PasswordHash) (bool, error)
}
