package latestanalyses

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type Query struct {
	tenantID   string
	projectIDs []string
}

func NewQuery(tenantID string, projectIDs []string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	for _, projectID := range projectIDs {
		if _, err := uuid.Parse(projectID); err != nil {
			return Query{}, fmt.Errorf("%w: project id %q is not a uuid", ErrInvalidQuery, projectID)
		}
	}
	return Query{tenantID: tenantID, projectIDs: append([]string(nil), projectIDs...)}, nil
}

func (q Query) TenantID() string { return q.tenantID }

func (q Query) ProjectIDs() []string { return append([]string(nil), q.projectIDs...) }
