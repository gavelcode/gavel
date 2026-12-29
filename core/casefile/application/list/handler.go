package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/projectids"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	lister      Finder
	gavelspaces GavelspaceProjects
	projects    projectids.ProjectIDs
	keys        ProjectKeys
}

func NewHandler(lister Finder, gavelspaces GavelspaceProjects, projects projectids.ProjectIDs, keys ProjectKeys) *Handler {
	if lister == nil {
		panic("query/casefile/list: lister must not be nil")
	}
	if gavelspaces == nil {
		panic("query/casefile/list: gavelspaces must not be nil")
	}
	if projects == nil {
		panic("query/casefile/list: projects must not be nil")
	}
	if keys == nil {
		panic("query/casefile/list: keys must not be nil")
	}
	return &Handler{lister: lister, gavelspaces: gavelspaces, projects: projects, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	filters := query.Filters()
	if !query.ProjectKey().IsZero() {
		var err error
		filters.ProjectID, err = h.projects.IDOf(ctx, tenantID, query.ProjectKey())
		if err != nil {
			return Result{}, fmt.Errorf("id of project %s: %w", query.ProjectKey(), err)
		}
	}
	if query.ProjectKey().IsZero() && !filters.ProjectID.IsZero() {
		known, err := h.keys.KeysOf(ctx, tenantID, []projectvo.ProjectID{filters.ProjectID})
		if err != nil {
			return Result{}, fmt.Errorf("project %s of the list: %w", filters.ProjectID, err)
		}
		if _, ok := known[filters.ProjectID.String()]; !ok {
			return Result{}, fmt.Errorf("%w: %s", ErrUnknownProject, filters.ProjectID)
		}
	}
	if query.Gavelspace() != "" {
		var err error
		filters.InProjects, err = h.gavelspaces.ProjectIDsOf(ctx, tenantID, query.Gavelspace())
		if err != nil {
			return Result{}, fmt.Errorf("projects of gavelspace %s: %w", query.Gavelspace(), err)
		}
		if len(filters.InProjects) == 0 {
			return Result{}, nil
		}
	}
	items, total, err := h.lister.List(ctx, tenantID, filters, query.Limit(), query.Offset())
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, Total: total}, nil
}
