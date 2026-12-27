package projectkeys

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/pleading/application/list"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ list.ProjectKeys = (*Resolver)(nil)
	_ get.ProjectKeys  = (*Resolver)(nil)
)

type Resolver struct {
	keys *getkeys.Handler
}

func New(keys *getkeys.Handler) *Resolver {
	if keys == nil {
		panic("projectkeys: getkeys handler must not be nil")
	}
	return &Resolver{keys: keys}
}

func (r *Resolver) KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	raw := make([]string, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		raw = append(raw, projectID.String())
	}
	query, err := getkeys.NewQuery(tenantID.String(), raw)
	if err != nil {
		return nil, fmt.Errorf("project keys query: %w", err)
	}
	result, err := r.keys.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("keys of projects: %w", err)
	}
	return result.Keys, nil
}
