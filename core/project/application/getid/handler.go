package getid

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("getid: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	id, err := h.finder.IDOf(ctx, query.TenantID(), query.Key())
	if err != nil {
		return Result{}, fmt.Errorf("project id of key %q: %w", query.Key(), err)
	}
	return Result{ID: id}, nil
}
