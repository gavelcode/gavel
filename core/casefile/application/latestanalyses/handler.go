package latestanalyses

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("latestanalyses: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	if len(query.Followed()) == 0 {
		return Result{Analyses: map[string]Analysis{}}, nil
	}
	analyses, err := h.finder.LatestAnalyses(ctx, tenantID, query.Followed())
	if err != nil {
		return Result{}, fmt.Errorf("latest analyses of %d projects: %w", len(query.Followed()), err)
	}
	return Result{Analyses: analyses}, nil
}
