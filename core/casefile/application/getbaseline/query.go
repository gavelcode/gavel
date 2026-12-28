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
	key       projectvo.Key
	branch    string

	gavelspace    string
	hasGavelspace bool
}

func NewQuery(rawTenantID, rawProjectID, branch string, opts ...Option) (Query, error) {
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
	return finished(Query{tenantID: tenantID, projectID: projectID, branch: branch}, opts)
}

func NewQueryByKey(rawTenantID string, key projectvo.Key, branch string, opts ...Option) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if key.IsZero() {
		return Query{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidQuery)
	}
	return finished(Query{tenantID: tenantID, key: key, branch: branch}, opts)
}

func finished(q Query, opts []Option) (Query, error) {
	for _, opt := range opts {
		opt(&q)
	}
	if q.hasGavelspace && q.gavelspace == "" {
		return Query{}, fmt.Errorf("%w: gavelspace must not be empty", ErrInvalidQuery)
	}
	return q, nil
}

func (q Query) TenantID() tenant.TenantID      { return q.tenantID }
func (q Query) ProjectID() projectvo.ProjectID { return q.projectID }
func (q Query) ProjectKey() projectvo.Key      { return q.key }
func (q Query) Branch() string                 { return q.branch }

func (q Query) Gavelspace() (string, bool) { return q.gavelspace, q.hasGavelspace }
