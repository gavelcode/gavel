package population

import (
	"context"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	Population(ctx context.Context, slug tenantvo.Slug) (Result, error)
}
