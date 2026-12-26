package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type PasswordCredentialRepository interface {
	Save(ctx context.Context, credential passwordcredential.PasswordCredential) error
	ByUserID(ctx context.Context, userID user.UserID) (passwordcredential.PasswordCredential, error)
}
