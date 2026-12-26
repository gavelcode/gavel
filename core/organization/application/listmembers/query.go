package listmembers

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	text     string
	limit    int
	offset   int
}

func NewQuery(tenantID, text string, limit, offset int) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	parsed, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: parsed, text: strings.TrimSpace(text), limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Text() string              { return q.text }
func (q Query) Limit() int                { return q.limit }
func (q Query) Offset() int               { return q.offset }
