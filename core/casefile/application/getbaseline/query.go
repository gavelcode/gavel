package getbaseline

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	branch    string
}

func NewQuery(rawTenantID, rawProjectID, branch string) (Query, error) {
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
	projectID, err := projectvo.ParseProjectID(rawProjectID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: tenantID, projectID: projectID, branch: branch}, nil
}

func (q Query) TenantID() tenant.TenantID      { return q.tenantID }
func (q Query) ProjectID() projectvo.ProjectID { return q.projectID }
func (q Query) Branch() string                 { return q.branch }
