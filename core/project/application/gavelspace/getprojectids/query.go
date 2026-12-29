package getprojectids

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type Query struct {
	tenantID   tenant.TenantID
	gavelspace gavelspacevo.GavelspaceID
}

func NewQuery(tenantID, gavelspace string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	gavelspaceID, err := gavelspacevo.NewGavelspaceID(gavelspace)
	if err != nil {
		return Query{}, fmt.Errorf("%w: gavelspace name: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: tenantKey, gavelspace: gavelspaceID}, nil
}

func (q Query) TenantID() tenant.TenantID             { return q.tenantID }
func (q Query) Gavelspace() gavelspacevo.GavelspaceID { return q.gavelspace }
