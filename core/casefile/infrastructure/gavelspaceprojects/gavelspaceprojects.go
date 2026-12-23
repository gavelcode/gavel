package gavelspaceprojects

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

var (
	_ list.GavelspaceProjects         = (*Resolver)(nil)
	_ listfindings.GavelspaceProjects = (*Resolver)(nil)
)

type Resolver struct {
	projectIDs *getprojectids.Handler
}

func New(projectIDs *getprojectids.Handler) *Resolver {
	if projectIDs == nil {
		panic("gavelspaceprojects: getprojectids handler must not be nil")
	}
	return &Resolver{projectIDs: projectIDs}
}

func (r *Resolver) ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]string, error) {
	query, err := getprojectids.NewQuery(tenantID.String(), gavelspace)
	if err != nil {
		return nil, fmt.Errorf("gavelspace projects query: %w", err)
	}
	result, err := r.projectIDs.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("project ids of gavelspace: %w", err)
	}
	return result.ProjectIDs, nil
}
