package projectids

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/supporting/application/projectids"
	"github.com/usegavel/gavel/core/project/application/getid"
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

func (r *Resolver) IDOf(ctx context.Context, tenantID, key string) (string, error) {
	query, err := getid.NewQuery(tenantID, key)
	if err != nil {
		return "", fmt.Errorf("project id query: %w", err)
	}
	result, err := r.ids.Execute(ctx, query)
	if err != nil {
		return "", fmt.Errorf("id of project %q: %w", key, err)
	}
	return result.ID, nil
}
