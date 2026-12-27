package find

import (
	"context"
	"fmt"
)

type Handler struct {
	sources []Source
}

func NewHandler(sources ...Source) *Handler {
	if len(sources) == 0 {
		panic("find: at least one source is required")
	}
	for _, source := range sources {
		if source == nil {
			panic("find: source must not be nil")
		}
	}
	return &Handler{sources: append([]Source(nil), sources...)}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	found := make([][]SearchResult, len(h.sources))
	for index, source := range h.sources {
		items, err := source.Find(ctx, query.TenantID(), query.Text(), query.Limit())
		if err != nil {
			return Result{}, fmt.Errorf("search sources: %w", err)
		}
		found[index] = items
	}
	return Result{Items: shared(found, query.Limit())}, nil
}

func shared(found [][]SearchResult, limit int) []SearchResult {
	taken := make([]int, len(found))
	granted := 0
	for index, items := range found {
		taken[index] = min(len(items), equalShare(limit, len(found), index))
		granted += taken[index]
	}
	for granted < limit {
		progressed := false
		for index, items := range found {
			if granted < limit && taken[index] < len(items) {
				taken[index]++
				granted++
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	var items []SearchResult
	for index, kind := range found {
		items = append(items, kind[:taken[index]]...)
	}
	return items
}

func equalShare(limit, kinds, index int) int {
	share := limit / kinds
	if index < limit%kinds {
		share++
	}
	return share
}
