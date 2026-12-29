package searchprojects

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("searchprojects: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	matches, err := h.finder.FindOrderedByName(ctx, query.TenantID(), query.Text(), query.Limit())
	if err != nil {
		return Result{}, fmt.Errorf("search projects: %w", err)
	}
	return Result{Items: matches}, nil
}
