package find

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	text     string
	limit    int
}

func NewQuery(tenantID, text string, limit int) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(text) == "" {
		return Query{}, fmt.Errorf("%w: text must not be empty", ErrInvalidQuery)
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be positive", ErrInvalidQuery)
	}
	return Query{tenantID: tenantKey, text: strings.TrimSpace(text), limit: limit}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Text() string              { return q.text }
func (q Query) Limit() int                { return q.limit }
