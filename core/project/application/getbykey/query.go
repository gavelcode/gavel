package getbykey

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	key      string
}

func NewQuery(rawTenantID, key string) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(key) == "" {
		return Query{}, fmt.Errorf("%w: key must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, key: key}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Key() string               { return q.key }
