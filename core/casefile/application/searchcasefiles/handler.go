package searchcasefiles

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	finder Finder
	keys   listfindings.ProjectKeys
}

func NewHandler(finder Finder, keys listfindings.ProjectKeys) *Handler {
	if finder == nil {
		panic("searchcasefiles: finder must not be nil")
	}
	if keys == nil {
		panic("searchcasefiles: keys must not be nil")
	}
	return &Handler{finder: finder, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	matches, err := h.finder.Find(ctx, tenantID, query.Text(), query.Limit())
	if err != nil {
		return Result{}, fmt.Errorf("search case files: %w", err)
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
			return Result{}, fmt.Errorf("project of a case file: %w", err)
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
		match.Judged = match.Outcome != ""
		named[index] = match
	}
	return Result{Items: named}, nil
}
