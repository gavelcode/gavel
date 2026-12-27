package ownerofproject

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("ownerofproject: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	gavelspace, owned, err := h.finder.OwnerOf(ctx, query.TenantID(), query.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("find the gavelspace of project %s: %w", query.ProjectID(), err)
	}
	return Result{Owned: owned, Gavelspace: gavelspace}, nil
}
