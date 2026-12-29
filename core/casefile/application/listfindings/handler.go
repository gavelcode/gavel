package listfindings

import (
	"context"
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	lister      Finder
	gavelspaces GavelspaceProjects
	keys        ProjectKeys
	followed    FollowedBranches
}

func NewHandler(lister Finder, gavelspaces GavelspaceProjects, keys ProjectKeys, followed FollowedBranches) *Handler {
	if lister == nil {
		panic("query/finding/list: lister must not be nil")
	}
	if gavelspaces == nil {
		panic("query/finding/list: gavelspaces must not be nil")
	}
	if keys == nil {
		panic("query/finding/list: keys must not be nil")
	}
	if followed == nil {
		panic("query/finding/list: followed must not be nil")
	}
	return &Handler{lister: lister, gavelspaces: gavelspaces, keys: keys, followed: followed}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	filters := query.Filters()
	if !filters.ProjectID.IsZero() {
		known, err := h.keys.KeysOf(ctx, tenantID, []projectvo.ProjectID{filters.ProjectID})
		if err != nil {
			return Result{}, fmt.Errorf("project %s of the findings: %w", filters.ProjectID, err)
		}
		if _, ok := known[filters.ProjectID.String()]; !ok {
			return Result{}, fmt.Errorf("%w: %s", ErrUnknownProject, filters.ProjectID)
		}
	}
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
	if filters.CaseFileID.IsZero() {
		followed, err := h.followedIn(ctx, tenantID, filters)
		if err != nil {
			return Result{}, err
		}
		if len(followed) == 0 {
			return Result{}, nil
		}
		filters.Followed = followed
	}
	items, total, err := h.lister.List(ctx, tenantID, filters, query.Limit(), query.Offset())
	if err != nil {
		return Result{}, fmt.Errorf("list the findings: %w", err)
	}
	named, err := NameProjects(ctx, h.keys, tenantID, items)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: named, Total: total}, nil
}

func (h *Handler) followedIn(ctx context.Context, tenantID tenant.TenantID, filters Filters) ([]ProjectBranch, error) {
	asked := filters.ProjectIDs
	if !filters.ProjectID.IsZero() {
		asked = []projectvo.ProjectID{filters.ProjectID}
	}
	followed, err := h.followed.FollowedBranchesOf(ctx, tenantID, asked)
	if err != nil {
		return nil, fmt.Errorf("branches followed by the projects: %w", err)
	}
	if filters.ProjectID.IsZero() || len(filters.ProjectIDs) == 0 {
		return followed, nil
	}
	inScope := make([]ProjectBranch, 0, len(followed))
	for _, pair := range followed {
		if slices.ContainsFunc(filters.ProjectIDs, pair.ProjectID.Equal) {
			inScope = append(inScope, pair)
		}
	}
	return inScope, nil
}
