package services_test

import (
	"context"
	"testing"

	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

type fakeHasher struct{}

func (fakeHasher) Hash(context.Context, password.Password) (password.PasswordHash, error) {
	return password.PasswordHash{}, nil
}
func (fakeHasher) Verify(context.Context, string, password.PasswordHash) (bool, error) {
	return false, nil
}

type fakeSecretGen struct{}

func (fakeSecretGen) NewSessionToken() (sessionvo.Token, error) { return sessionvo.Token{}, nil }
func (fakeSecretGen) NewAPITokenSecret() (apitokenvo.Secret, error) {
	return apitokenvo.Secret{}, nil
}

func TestPortsAreSatisfiedByImplementations(t *testing.T) {
	var _ services.PasswordHasher = fakeHasher{}
	var _ services.SecretGenerator = fakeSecretGen{}
}
