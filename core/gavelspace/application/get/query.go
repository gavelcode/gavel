package get

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	name     string
}

func NewQuery(tenantID, name string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(name) == "" {
		return Query{}, fmt.Errorf("%w: name must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantKey, name: name}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Name() string              { return q.name }
