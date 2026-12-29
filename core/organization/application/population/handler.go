package population

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("organization/population: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	census, err := h.finder.Population(ctx, query.Slug())
	if err != nil {
		return Result{}, fmt.Errorf("count the people of the organization: %w", err)
	}
	return census, nil
}
