package listfindings

import (
	"context"
	"fmt"
)

type Handler struct {
	lister      Finder
	gavelspaces GavelspaceProjects
	keys        ProjectKeys
}

func NewHandler(lister Finder, gavelspaces GavelspaceProjects, keys ProjectKeys) *Handler {
	if lister == nil {
		panic("query/finding/list: lister must not be nil")
	}
	if gavelspaces == nil {
		panic("query/finding/list: gavelspaces must not be nil")
	}
	if keys == nil {
		panic("query/finding/list: keys must not be nil")
	}
	return &Handler{lister: lister, gavelspaces: gavelspaces, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	filters := query.Filters()
	if filters.Gavelspace != "" {
		var err error
		filters.ProjectIDs, err = h.gavelspaces.ProjectIDsOf(ctx, tenantID, filters.Gavelspace)
		if err != nil {
			return Result{}, fmt.Errorf("projects of gavelspace %s: %w", filters.Gavelspace, err)
		}
		if len(filters.ProjectIDs) == 0 {
			return Result{}, nil
		}
		filters.Gavelspace = ""
	}
	items, total, err := h.lister.List(ctx, tenantID, filters, query.Limit(), query.Offset())
	if err != nil {
		return Result{}, err
	}
	named, err := NameProjects(ctx, h.keys, tenantID, items)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: named, Total: total}, nil
}
