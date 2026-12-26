package latestanalyses

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Request struct {
	ProjectID string
	Branch    string
}

type Query struct {
	tenantID tenant.TenantID
	followed []ProjectBranch
}

func NewQuery(rawTenantID string, requests []Request) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	followed := make([]ProjectBranch, 0, len(requests))
	for _, request := range requests {
		projectID, err := projectvo.ParseProjectID(request.ProjectID)
		if err != nil {
			return Query{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
		}
		branch, err := casefilevo.NewBranch(request.Branch)
		if err != nil {
			return Query{}, fmt.Errorf("%w: branch of project %s: %w", ErrInvalidQuery, projectID, err)
		}
		followed = append(followed, NewProjectBranch(projectID, branch))
	}
	return Query{tenantID: tenantID, followed: followed}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }

func (q Query) Followed() []ProjectBranch {
	return append([]ProjectBranch(nil), q.followed...)
}
