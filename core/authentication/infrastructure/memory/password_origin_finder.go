package memory

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var _ tokenstanding.Finder = (*PasswordOriginFinder)(nil)

type PasswordOriginFinder struct {
	credentials *PasswordCredentialRepository
}

func NewPasswordOriginFinder(credentials *PasswordCredentialRepository) *PasswordOriginFinder {
	return &PasswordOriginFinder{credentials: credentials}
}

func (f *PasswordOriginFinder) PasswordOrigin(ctx context.Context, userID uservo.UserID) (password.Origin, error) {
	credential, err := f.credentials.ByUserID(ctx, userID)
	if err != nil {
		return password.Origin{}, fmt.Errorf("read who set the password of %s: %w", userID, err)
	}
	return credential.Origin(), nil
}
