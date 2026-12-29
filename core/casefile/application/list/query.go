package list

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID   tenant.TenantID
	projectKey projectvo.Key
	filters    Filters
	gavelspace string
	limit      int
	offset     int
}

func NewQuery(rawTenantID string, criteria Criteria, limit, offset int) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	hasID := strings.TrimSpace(criteria.ProjectID) != ""
	hasKey := strings.TrimSpace(criteria.ProjectKey) != ""
	if hasID && hasKey {
		return Query{}, fmt.Errorf("%w: the project is given by its id or by its key, not both", ErrInvalidQuery)
	}
	if !hasID && !hasKey && strings.TrimSpace(criteria.Gavelspace) == "" {
		return Query{}, fmt.Errorf("%w: project_id, project key or gavelspace must be set", ErrInvalidQuery)
	}
	var filters Filters
	var projectKey projectvo.Key
	if hasKey {
		projectKey, err = projectvo.NewKey(criteria.ProjectKey)
		if err != nil {
			return Query{}, fmt.Errorf("%w: %q is not a project key: %w", ErrUnknownProject, criteria.ProjectKey, err)
		}
	}
	if strings.TrimSpace(criteria.ProjectID) != "" {
		filters.ProjectID, err = projectvo.ParseProjectID(criteria.ProjectID)
		if err != nil {
			return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
		}
	}
	if strings.TrimSpace(criteria.Branch) != "" {
		filters.Branch, err = casefilevo.NewBranch(criteria.Branch)
		if err != nil {
			return Query{}, fmt.Errorf("%w: branch: %w", ErrInvalidQuery, err)
		}
	}
	filters.OnlyState = criteria.OnlyState
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, projectKey: projectKey, filters: filters, gavelspace: criteria.Gavelspace, limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) ProjectKey() projectvo.Key { return q.projectKey }
func (q Query) Filters() Filters          { return q.filters }
func (q Query) Gavelspace() string        { return q.gavelspace }
func (q Query) Limit() int                { return q.limit }
func (q Query) Offset() int               { return q.offset }
