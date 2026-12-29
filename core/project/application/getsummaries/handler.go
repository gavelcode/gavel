package getsummaries

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/application/list"
)

type Handler struct {
	finder   Finder
	analyses latestanalysis.Finder
}

func NewHandler(finder Finder, analyses latestanalysis.Finder) *Handler {
	if finder == nil {
		panic("getsummaries: finder must not be nil")
	}
	if analyses == nil {
		panic("getsummaries: analyses must not be nil")
	}
	return &Handler{finder: finder, analyses: analyses}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	projectIDs := query.ProjectIDs()
	if len(projectIDs) == 0 {
		return Result{}, nil
	}
	summaries, err := h.finder.SummariesOrderedByName(ctx, query.TenantID(), projectIDs)
	if err != nil {
		return Result{}, fmt.Errorf("project summaries: %w", err)
	}
	completed, err := list.WithLatestAnalysis(ctx, h.analyses, query.TenantID(), summaries)
	if err != nil {
		return Result{}, fmt.Errorf("complete project summaries: %w", err)
	}
	return Result{Summaries: completed}, nil
}
