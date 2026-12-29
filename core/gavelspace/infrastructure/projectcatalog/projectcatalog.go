package projectcatalog

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/gavelspace/declare"
	"github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	"github.com/usegavel/gavel/core/project/application/getid"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ registerproject.Projects = (*Resolver)(nil)
	_ declare.Projects         = (*Resolver)(nil)
)

type Resolver struct {
	keys *getkeys.Handler
	ids  *getid.Handler
}

func New(keys *getkeys.Handler, ids *getid.Handler) *Resolver {
	if keys == nil {
		panic("projectcatalog: getkeys handler must not be nil")
	}
	if ids == nil {
		panic("projectcatalog: getid handler must not be nil")
	}
	return &Resolver{keys: keys, ids: ids}
}

func (r *Resolver) Exists(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (bool, error) {
	query, err := getkeys.NewQuery(tenantID.String(), []string{projectID.String()})
	if err != nil {
		return false, fmt.Errorf("project keys query: %w", err)
	}
	result, err := r.keys.Execute(ctx, query)
	if err != nil {
		return false, fmt.Errorf("keys of project %s: %w", projectID, err)
	}
	_, found := result.Keys[projectID.String()]
	return found, nil
}

func (r *Resolver) IDsOf(ctx context.Context, tenantID tenant.TenantID, keys []projectvo.Key) (map[string]projectvo.ProjectID, error) {
	found := make(map[string]projectvo.ProjectID, len(keys))
	for _, key := range keys {
		query, err := getid.NewQuery(tenantID.String(), key.String())
		if err != nil {
			return nil, fmt.Errorf("project id query: %w", err)
		}
		result, err := r.ids.Execute(ctx, query)
		if failure.Of(err) == failure.NotFound {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("id of project %q: %w", key, err)
		}
		id, err := projectvo.ParseProjectID(result.ID)
		if err != nil {
			return nil, database.Unreadable("project "+key.String(), fmt.Errorf("id: %w", err))
		}
		found[key.String()] = id
	}
	return found, nil
}
