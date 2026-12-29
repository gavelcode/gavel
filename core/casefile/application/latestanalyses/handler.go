package latestanalyses

import (
	"context"
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	finder   Finder
	followed listfindings.FollowedBranches
}

func NewHandler(finder Finder, followed listfindings.FollowedBranches) *Handler {
	if finder == nil {
		panic("latestanalyses: finder must not be nil")
	}
	if followed == nil {
		panic("latestanalyses: followed must not be nil")
	}
	return &Handler{finder: finder, followed: followed}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	if len(query.Followed()) == 0 {
		return Result{Analyses: map[string]Analysis{}}, nil
	}
	asked := query.Followed()
	projectIDs := make([]projectvo.ProjectID, 0, len(asked))
	for _, pair := range asked {
		projectIDs = append(projectIDs, pair.ProjectID())
	}
	known, err := h.followed.FollowedBranchesOf(ctx, tenantID, projectIDs)
	if err != nil {
		return Result{}, fmt.Errorf("branches followed by %d projects: %w", len(projectIDs), err)
	}
	withFormer := make([]ProjectBranch, 0, len(asked))
	for _, pair := range asked {
		index := slices.IndexFunc(known, func(each listfindings.ProjectBranch) bool { return each.ProjectID.Equal(pair.ProjectID()) })
		if index >= 0 {
			pair = pair.WithFormer(known[index].Former)
		}
		withFormer = append(withFormer, pair)
	}
	analyses, err := h.finder.LatestAnalyses(ctx, tenantID, withFormer)
	if err != nil {
		return Result{}, fmt.Errorf("latest analyses of %d projects: %w", len(asked), err)
	}
	return Result{Analyses: analyses}, nil
}
