package getsummaries

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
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

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(q.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectIDs := q.ProjectIDs()
	if len(projectIDs) == 0 {
		return Result{}, nil
	}
	summaries, err := h.finder.SummariesOf(ctx, tenantID, projectIDs)
	if err != nil {
		return Result{}, fmt.Errorf("project summaries: %w", err)
	}
	completed, err := list.WithLatestAnalysis(ctx, h.analyses, tenantID, summaries)
	if err != nil {
		return Result{}, fmt.Errorf("complete project summaries: %w", err)
	}
	return Result{Summaries: completed}, nil
}
