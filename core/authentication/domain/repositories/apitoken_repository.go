package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

type APITokenRepository interface {
	Save(ctx context.Context, token apitoken.APIToken) error
	ByID(ctx context.Context, id apitokenvo.APITokenID) (apitoken.APIToken, error)
	ByTokenHash(ctx context.Context, hash apitokenvo.SecretHash) (apitoken.APIToken, error)
}
