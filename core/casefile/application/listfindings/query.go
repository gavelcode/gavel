package listfindings

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	filters  Filters
	limit    int
	offset   int
}

func NewQuery(rawTenantID string, filters Filters, limit, offset int) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, filters: filters, limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Filters() Filters          { return q.filters }
func (q Query) Limit() int                { return q.limit }
func (q Query) Offset() int               { return q.offset }
