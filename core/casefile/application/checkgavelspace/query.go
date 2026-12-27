package checkgavelspace

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID   tenant.TenantID
	projectID  projectvo.ProjectID
	gavelspace string
}

func NewQuery(tenantID, projectID, gavelspace string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(projectID) == "" {
		return Query{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidQuery)
	}
	projectKey, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
	}
	name := strings.TrimSpace(gavelspace)
	if name == "" {
		return Query{}, fmt.Errorf("%w: gavelspace must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantKey, projectID: projectKey, gavelspace: name}, nil
}

func (q Query) TenantID() tenant.TenantID      { return q.tenantID }
func (q Query) ProjectID() projectvo.ProjectID { return q.projectID }
func (q Query) Gavelspace() string             { return q.gavelspace }
