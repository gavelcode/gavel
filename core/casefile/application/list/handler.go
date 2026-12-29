package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/projectids"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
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
		return Result{}, fmt.Errorf("list the case files: %w", err)
	}
	items, err = h.nameProjects(ctx, tenantID, items)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, Total: total}, nil
}

func (h *Handler) nameProjects(ctx context.Context, tenantID tenant.TenantID, items []CaseFileSummary) ([]CaseFileSummary, error) {
	if len(items) == 0 {
		return items, nil
	}
	seen := make(map[string]struct{}, len(items))
	projectIDs := make([]projectvo.ProjectID, 0, len(items))
	for _, item := range items {
		if _, dup := seen[item.ProjectID]; dup {
			continue
		}
		seen[item.ProjectID] = struct{}{}
		projectID, err := projectvo.ParseProjectID(item.ProjectID)
		if err != nil {
			return nil, fmt.Errorf("project of case file %s: %w", item.ID, err)
		}
		projectIDs = append(projectIDs, projectID)
	}
	keys, err := h.keys.KeysOf(ctx, tenantID, projectIDs)
	if err != nil {
		return nil, fmt.Errorf("project keys of the runs: %w", err)
	}
	named := make([]CaseFileSummary, len(items))
	for index, item := range items {
		item.ProjectKey = keys[item.ProjectID]
		named[index] = item
	}
	return named, nil
}
