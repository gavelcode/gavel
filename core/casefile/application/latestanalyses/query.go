package latestanalyses

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID   tenant.TenantID
	projectIDs []projectvo.ProjectID
}

func NewQuery(rawTenantID string, rawProjectIDs []string) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	projectIDs := make([]projectvo.ProjectID, 0, len(rawProjectIDs))
	for _, raw := range rawProjectIDs {
		projectID, err := projectvo.ParseProjectID(raw)
		if err != nil {
			return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
		}
		projectIDs = append(projectIDs, projectID)
	}
	return Query{tenantID: tenantID, projectIDs: projectIDs}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }

func (q Query) ProjectIDs() []projectvo.ProjectID {
	return append([]projectvo.ProjectID(nil), q.projectIDs...)
}
