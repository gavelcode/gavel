package searchfindings

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	finder   Finder
	followed listfindings.FollowedBranches
	keys     listfindings.ProjectKeys
}

func NewHandler(finder Finder, followed listfindings.FollowedBranches, keys listfindings.ProjectKeys) *Handler {
	if finder == nil {
		panic("searchfindings: finder must not be nil")
	}
	if followed == nil {
		panic("searchfindings: followed must not be nil")
	}
	if keys == nil {
		panic("searchfindings: keys must not be nil")
	}
	return &Handler{finder: finder, followed: followed, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	followed, err := h.followed.FollowedBranchesOf(ctx, tenantID, nil)
	if err != nil {
		return Result{}, fmt.Errorf("branches followed by the projects: %w", err)
	}
	if len(followed) == 0 {
		return Result{}, nil
	}
	matches, err := h.finder.Find(ctx, tenantID, followed, query.Text(), query.Limit())
	if err != nil {
		return Result{}, fmt.Errorf("search findings: %w", err)
	}
	if len(matches) == 0 {
		return Result{}, nil
	}
	ids := make([]projectvo.ProjectID, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))
	for _, match := range matches {
		if _, dup := seen[match.ProjectID]; dup {
			continue
		}
		seen[match.ProjectID] = struct{}{}
		projectID, err := projectvo.ParseProjectID(match.ProjectID)
		if err != nil {
			return Result{}, fmt.Errorf("project of a finding: %w", err)
		}
		ids = append(ids, projectID)
	}
	keys, err := h.keys.KeysOf(ctx, tenantID, ids)
	if err != nil {
		return Result{}, fmt.Errorf("project keys: %w", err)
	}
	named := make([]Match, len(matches))
	for index, match := range matches {
		match.ProjectKey = keys[match.ProjectID]
		named[index] = match
	}
	return Result{Items: named}, nil
}
