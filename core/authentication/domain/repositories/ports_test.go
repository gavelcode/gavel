package repositories_test

import (
	"context"
	"testing"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type fakeSessionRepo struct{}

func (fakeSessionRepo) Save(context.Context, session.Session) error { return nil }
func (fakeSessionRepo) ByTokenHash(context.Context, sessionvo.TokenHash) (session.Session, error) {
	return session.Session{}, nil
}
func (fakeSessionRepo) DeleteAllForUser(context.Context, uservo.UserID) error   { return nil }
func (fakeSessionRepo) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }

type fakeAPITokenRepo struct{}

func (fakeAPITokenRepo) Save(context.Context, apitoken.APIToken) error { return nil }
func (fakeAPITokenRepo) ByID(context.Context, apitokenvo.APITokenID) (apitoken.APIToken, error) {
	return apitoken.APIToken{}, nil
}
func (fakeAPITokenRepo) ByTokenHash(context.Context, apitokenvo.SecretHash) (apitoken.APIToken, error) {
	return apitoken.APIToken{}, nil
}

func TestPortsAreSatisfiedByImplementations(t *testing.T) {
	var _ repositories.SessionRepository = fakeSessionRepo{}
	var _ repositories.APITokenRepository = fakeAPITokenRepo{}
}
