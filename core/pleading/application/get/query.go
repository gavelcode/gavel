package get

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

type Query struct {
	tenantID tenant.TenantID
	id       valueobjects.PleadingID
}

func NewQuery(tenantID, pleadingID string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	parsedTenantID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(pleadingID) == "" {
		return Query{}, fmt.Errorf("%w: id must not be empty", ErrInvalidQuery)
	}
	parsedID, err := valueobjects.ParsePleadingID(pleadingID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: pleading id: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: parsedTenantID, id: parsedID}, nil
}

func (q Query) TenantID() tenant.TenantID   { return q.tenantID }
func (q Query) ID() valueobjects.PleadingID { return q.id }
