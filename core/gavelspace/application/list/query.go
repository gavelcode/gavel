package list

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	limit    int
	offset   int
}

func NewQuery(tenantID string, limit, offset int) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be positive", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: tenantKey, limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Limit() int                { return q.limit }
func (q Query) Offset() int               { return q.offset }
