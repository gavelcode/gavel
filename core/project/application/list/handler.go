package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

type Handler struct {
	lister   Finder
	analyses latestanalysis.Finder
}

func NewHandler(lister Finder, analyses latestanalysis.Finder) *Handler {
	if lister == nil {
		panic("query/project/list: lister must not be nil")
	}
	if analyses == nil {
		panic("query/project/list: analyses must not be nil")
	}
	return &Handler{lister: lister, analyses: analyses}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	items, total, err := h.lister.List(ctx, q.TenantID(), q.Limit(), q.Offset())
	if err != nil {
		return Result{}, fmt.Errorf("list the projects of tenant %s: %w", q.TenantID(), err)
	}
	completed, err := WithLatestAnalysis(ctx, h.analyses, q.TenantID(), items)
	if err != nil {
		return Result{}, fmt.Errorf("complete the projects with their latest analysis: %w", err)
	}
	return Result{Items: completed, Total: total}, nil
}
