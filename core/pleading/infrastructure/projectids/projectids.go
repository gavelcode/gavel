package projectids

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/pleading/application/projectids"
	"github.com/usegavel/gavel/core/project/application/getid"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ projectids.ProjectIDs = (*Resolver)(nil)

type Resolver struct {
	ids *getid.Handler
}

func New(ids *getid.Handler) *Resolver {
	if ids == nil {
		panic("projectids: getid handler must not be nil")
	}
	return &Resolver{ids: ids}
}

func (r *Resolver) IDOf(ctx context.Context, tenantID tenant.TenantID, key projectvo.Key) (projectvo.ProjectID, error) {
	query, err := getid.NewQuery(tenantID.String(), key.String())
	if err != nil {
		return projectvo.ProjectID{}, fmt.Errorf("project id query: %w", err)
	}
	result, err := r.ids.Execute(ctx, query)
	if err != nil {
		return projectvo.ProjectID{}, fmt.Errorf("id of project %q: %w", key, err)
	}
	id, err := projectvo.ParseProjectID(result.ID)
	if err != nil {
		return projectvo.ProjectID{}, database.Unreadable("project "+key.String(), fmt.Errorf("id %q is not an id: %w", result.ID, err))
	}
	return id, nil
}
