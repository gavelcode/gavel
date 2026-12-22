package getpolicy

import (
	"fmt"
	"strings"
)

type Query struct {
	tenantID  string
	projectID string
}

func NewQuery(tenantID, projectID string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(projectID) == "" {
		return Query{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, projectID: projectID}, nil
}

func (q Query) TenantID() string  { return q.tenantID }
func (q Query) ProjectID() string { return q.projectID }
