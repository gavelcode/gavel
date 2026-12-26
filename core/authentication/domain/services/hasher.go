package services

import "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"

type PasswordHasher interface {
	Hash(plain string) (user.PasswordHash, error)
	Verify(plain string, hash user.PasswordHash) (bool, error)
}
