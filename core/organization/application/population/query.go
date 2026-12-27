package population

import (
	"fmt"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	slug tenantvo.Slug
}

func NewQuery(tenantSlug string) (Query, error) {
	slug, err := tenantvo.NewSlug(tenantSlug)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant: %w", ErrInvalidQuery, err)
	}
	return Query{slug: slug}, nil
}

func (q Query) Slug() tenantvo.Slug { return q.slug }
