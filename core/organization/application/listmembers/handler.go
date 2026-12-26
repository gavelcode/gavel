package listmembers

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("organization/listmembers: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	records, total, err := h.finder.Find(ctx, query.TenantID(), query.Text(), query.Limit(), query.Offset())
	if err != nil {
		return Result{}, fmt.Errorf("list the members of the organization: %w", err)
	}
	return Result{Members: records, Total: total}, nil
}
