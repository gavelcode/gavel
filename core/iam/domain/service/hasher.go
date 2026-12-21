package service

import "github.com/usegavel/gavel/core/iam/domain/model/user"

type PasswordHasher interface {
	Hash(plain string) (user.PasswordHash, error)
	Verify(plain string, hash user.PasswordHash) (bool, error)
}
