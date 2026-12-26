package list

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID   tenant.TenantID
	projectID  projectvo.ProjectID
	status     string
	gavelspace string
	limit      int
	offset     int
}

func NewQuery(tenantID, projectID, status, gavelspace string, limit, offset int) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	parsedTenantID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	var parsedProjectID projectvo.ProjectID
	if projectID != "" {
		parsedProjectID, err = projectvo.ParseProjectID(projectID)
		if err != nil {
			return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
		}
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: parsedTenantID, projectID: parsedProjectID, status: status, gavelspace: gavelspace, limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID      { return q.tenantID }
func (q Query) ProjectID() projectvo.ProjectID { return q.projectID }
func (q Query) Status() string                 { return q.status }
func (q Query) Gavelspace() string             { return q.gavelspace }
func (q Query) Limit() int                     { return q.limit }
func (q Query) Offset() int                    { return q.offset }
