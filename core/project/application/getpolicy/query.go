package getpolicy

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID  tenant.TenantID
	projectID valueobjects.ProjectID
}

func NewQuery(rawTenantID, rawProjectID string) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(rawProjectID) == "" {
		return Query{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidQuery)
	}
	projectID, err := valueobjects.ParseProjectID(rawProjectID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: tenantID, projectID: projectID}, nil
}

func (q Query) TenantID() tenant.TenantID         { return q.tenantID }
func (q Query) ProjectID() valueobjects.ProjectID { return q.projectID }
