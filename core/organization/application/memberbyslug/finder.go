package memberbyslug

import (
	"context"

	"github.com/usegavel/gavel/core/organization/application/memberview"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Finder interface {
	BySlugAndEmail(ctx context.Context, slug tenantvo.Slug, email uservo.Email) (memberview.Member, error)
}
