package list

import (
	"context"
	"fmt"
)

type Handler struct {
	lister Finder
}

func NewHandler(lister Finder) *Handler {
	if lister == nil {
		panic("query/gavelspace/list: lister must not be nil")
	}
	return &Handler{lister: lister}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	tenantID := q.TenantID()
	items, total, err := h.lister.List(ctx, tenantID, q.Limit(), q.Offset())
	if err != nil {
		return Result{}, fmt.Errorf("list the gavelspaces of tenant %s: %w", tenantID, err)
	}
	return Result{Items: items, Total: total}, nil
}
