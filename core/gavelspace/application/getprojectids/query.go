package getprojectids

import (
	"fmt"
	"strings"
)

type Query struct {
	tenantID   string
	gavelspace string
}

func NewQuery(tenantID, gavelspace string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(gavelspace) == "" {
		return Query{}, fmt.Errorf("%w: gavelspace must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, gavelspace: gavelspace}, nil
}

func (q Query) TenantID() string   { return q.tenantID }
func (q Query) Gavelspace() string { return q.gavelspace }
