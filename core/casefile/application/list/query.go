package list

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID   tenant.TenantID
	projectID  projectvo.ProjectID
	gavelspace string
	limit      int
	offset     int
}

func NewQuery(rawTenantID, rawProjectID, gavelspace string, limit, offset int) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(rawProjectID) == "" && strings.TrimSpace(gavelspace) == "" {
		return Query{}, fmt.Errorf("%w: projectID or gavelspace must be set", ErrInvalidQuery)
	}
	var projectID projectvo.ProjectID
	if strings.TrimSpace(rawProjectID) != "" {
		projectID, err = projectvo.ParseProjectID(rawProjectID)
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
	return Query{tenantID: tenantID, projectID: projectID, gavelspace: gavelspace, limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID      { return q.tenantID }
func (q Query) ProjectID() projectvo.ProjectID { return q.projectID }
func (q Query) Gavelspace() string             { return q.gavelspace }
func (q Query) Limit() int                     { return q.limit }
func (q Query) Offset() int                    { return q.offset }
