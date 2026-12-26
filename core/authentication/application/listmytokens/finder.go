package listmytokens

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Finder interface {
	ListOfUser(ctx context.Context, userID user.UserID, limit, offset int) ([]TokenRecord, int, error)
}
