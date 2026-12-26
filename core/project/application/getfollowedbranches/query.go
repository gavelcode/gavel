package getfollowedbranches

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID   tenant.TenantID
	projectIDs []valueobjects.ProjectID
}

func NewQuery(rawTenantID string, rawProjectIDs []string) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	projectIDs := make([]valueobjects.ProjectID, 0, len(rawProjectIDs))
	for _, raw := range rawProjectIDs {
		projectID, err := valueobjects.ParseProjectID(raw)
		if err != nil {
			return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
		}
		projectIDs = append(projectIDs, projectID)
	}
	return Query{tenantID: tenantID, projectIDs: projectIDs}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }

func (q Query) ProjectIDs() []valueobjects.ProjectID {
	return append([]valueobjects.ProjectID(nil), q.projectIDs...)
}
