package gavelspaceprojects

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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

func (r *Resolver) ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error) {
	query, err := getprojectids.NewQuery(tenantID.String(), gavelspace)
	if err != nil {
		return nil, fmt.Errorf("gavelspace projects query: %w", err)
	}
	result, err := r.projectIDs.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("project ids of gavelspace: %w", err)
	}
	ids := make([]projectvo.ProjectID, 0, len(result.ProjectIDs))
	for _, raw := range result.ProjectIDs {
		parsed, err := projectvo.ParseProjectID(raw)
		if err != nil {
			return nil, database.Unreadable("gavelspace "+gavelspace, fmt.Errorf("project id %q: %w", raw, err))
		}
		ids = append(ids, parsed)
	}
	return ids, nil
}
