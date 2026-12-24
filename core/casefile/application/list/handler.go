package list

import (
	"context"
	"fmt"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	lister      Finder
	gavelspaces GavelspaceProjects
}

func NewHandler(lister Finder, gavelspaces GavelspaceProjects) *Handler {
	if lister == nil {
		panic("query/casefile/list: lister must not be nil")
	}
	if gavelspaces == nil {
		panic("query/casefile/list: gavelspaces must not be nil")
	}
	return &Handler{lister: lister, gavelspaces: gavelspaces}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	var inProjects []projectvo.ProjectID
	if query.Gavelspace() != "" {
		var err error
		inProjects, err = h.gavelspaces.ProjectIDsOf(ctx, tenantID, query.Gavelspace())
		if err != nil {
			return Result{}, fmt.Errorf("projects of gavelspace %s: %w", query.Gavelspace(), err)
		}
		if len(inProjects) == 0 {
			return Result{}, nil
		}
	}
	items, total, err := h.lister.ListByProject(ctx, tenantID, query.ProjectID(), inProjects, query.Limit(), query.Offset())
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, Total: total}, nil
}
