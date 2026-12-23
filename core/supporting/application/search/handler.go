package search

import (
	"context"
	"fmt"
)

type Handler struct {
	sources []Source
}

func NewHandler(sources ...Source) *Handler {
	if len(sources) == 0 {
		panic("query/search: at least one source is required")
	}
	for _, source := range sources {
		if source == nil {
			panic("query/search: source must not be nil")
		}
	}
	return &Handler{sources: append([]Source(nil), sources...)}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	var items []SearchResult
	for _, source := range h.sources {
		remaining := query.Limit() - len(items)
		if remaining <= 0 {
			break
		}
		found, err := source.Find(ctx, query.TenantID(), query.Text(), remaining)
		if err != nil {
			return Result{}, fmt.Errorf("search sources: %w", err)
		}
		items = append(items, found...)
	}
	return Result{Items: items}, nil
}
