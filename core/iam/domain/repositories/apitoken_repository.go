package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
)

type APITokenRepository interface {
	Save(ctx context.Context, token apitoken.APIToken) error
	ByID(ctx context.Context, id apitokenvo.APITokenID) (apitoken.APIToken, error)
	ByTokenHash(ctx context.Context, hash apitokenvo.SecretHash) (apitoken.APIToken, error)
	ListByUser(ctx context.Context, userID user.UserID) ([]apitoken.APIToken, error)
}
