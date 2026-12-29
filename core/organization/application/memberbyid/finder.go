package memberbyid

import (
	"context"

	"github.com/usegavel/gavel/core/organization/application/memberview"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Finder interface {
	ByID(ctx context.Context, userID uservo.UserID) (memberview.Member, error)
}
