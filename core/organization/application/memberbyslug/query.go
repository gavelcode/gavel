package memberbyslug

import (
	"fmt"
	"strings"
)

type Query struct {
	tenantSlug string
	email      string
}

func NewQuery(tenantSlug, email string) (Query, error) {
	if strings.TrimSpace(tenantSlug) == "" {
		return Query{}, fmt.Errorf("%w: tenant slug must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(email) == "" {
		return Query{}, fmt.Errorf("%w: email must not be empty", ErrInvalidQuery)
	}
	return Query{tenantSlug: tenantSlug, email: email}, nil
}

func (q Query) TenantSlug() string { return q.tenantSlug }
func (q Query) Email() string      { return q.email }
