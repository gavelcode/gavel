package memberbyid

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("organization/memberbyid: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	found, err := h.finder.ByID(ctx, query.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	return Result{Member: found}, nil
}
