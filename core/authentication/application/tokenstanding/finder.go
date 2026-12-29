package tokenstanding

import (
	"context"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Finder interface {
	PasswordOrigin(ctx context.Context, userID uservo.UserID) (password.Origin, error)
}
