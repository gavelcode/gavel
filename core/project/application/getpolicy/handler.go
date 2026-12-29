package getpolicy

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("getpolicy: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	found, err := h.finder.Policy(ctx, q.TenantID(), q.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("load project policy: %w", err)
	}
	return found, nil
}
