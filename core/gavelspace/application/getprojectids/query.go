package getprojectids

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID   tenant.TenantID
	gavelspace string
}

func NewQuery(tenantID, gavelspace string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(gavelspace) == "" {
		return Query{}, fmt.Errorf("%w: gavelspace must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantKey, gavelspace: gavelspace}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Gavelspace() string        { return q.gavelspace }
