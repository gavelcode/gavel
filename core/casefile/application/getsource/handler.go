package getsource

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("getsource: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	found, err := h.finder.Find(ctx, query.TenantID(), query.CaseFileID(), query.Path())
	if err != nil {
		return Result{}, fmt.Errorf("find the source %s of the case file %s: %w", query.Path(), query.CaseFileID(), err)
	}
	return found, nil
}
