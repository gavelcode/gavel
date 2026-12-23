package projectkeys

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getkeys"
)

var _ listfindings.ProjectKeys = (*Resolver)(nil)

type Resolver struct {
	keys *getkeys.Handler
}

func New(keys *getkeys.Handler) *Resolver {
	if keys == nil {
		panic("projectkeys: getkeys handler must not be nil")
	}
	return &Resolver{keys: keys}
}

func (r *Resolver) KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]string, error) {
	query, err := getkeys.NewQuery(tenantID.String(), projectIDs)
	if err != nil {
		return nil, fmt.Errorf("project keys query: %w", err)
	}
	result, err := r.keys.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("keys of projects: %w", err)
	}
	return result.Keys, nil
}
