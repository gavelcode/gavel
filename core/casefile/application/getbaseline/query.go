package getbaseline

import (
	"fmt"
	"strings"
)

type Query struct {
	tenantID  string
	projectID string
	branch    string
}

func NewQuery(tenantID, projectID, branch string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(projectID) == "" {
		return Query{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, projectID: projectID, branch: branch}, nil
}

func (q Query) TenantID() string  { return q.tenantID }
func (q Query) ProjectID() string { return q.projectID }
func (q Query) Branch() string    { return q.branch }
