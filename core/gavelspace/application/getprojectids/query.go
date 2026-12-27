package getprojectids

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID   tenant.TenantID
	gavelspace valueobjects.GavelspaceID
}

func NewQuery(tenantID, gavelspace string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	gavelspaceID, err := valueobjects.NewGavelspaceID(gavelspace)
	if err != nil {
		return Query{}, fmt.Errorf("%w: gavelspace name: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: tenantKey, gavelspace: gavelspaceID}, nil
}

func (q Query) TenantID() tenant.TenantID             { return q.tenantID }
func (q Query) Gavelspace() valueobjects.GavelspaceID { return q.gavelspace }
