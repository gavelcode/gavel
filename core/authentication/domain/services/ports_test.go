package services_test

import (
	"testing"

	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type fakeHasher struct{}

func (fakeHasher) Hash(string) (uservo.PasswordHash, error)         { return uservo.PasswordHash{}, nil }
func (fakeHasher) Verify(string, uservo.PasswordHash) (bool, error) { return false, nil }

type fakeSecretGen struct{}

func (fakeSecretGen) NewSessionToken() (sessionvo.Token, error) { return sessionvo.Token{}, nil }
func (fakeSecretGen) NewAPITokenSecret() (apitokenvo.Secret, error) {
	return apitokenvo.Secret{}, nil
}

func TestPortsAreSatisfiedByImplementations(t *testing.T) {
	var _ services.PasswordHasher = fakeHasher{}
	var _ services.SecretGenerator = fakeSecretGen{}
}
