package savesource

import (
	"context"
	"fmt"
)

type Handler struct {
	store Store
}

func NewHandler(store Store) *Handler {
	if store == nil {
		panic("savesource: store must not be nil")
	}
	return &Handler{store: store}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	files := cmd.Files()
	if err := h.store.Save(ctx, cmd.TenantID(), cmd.CaseFileID(), files); err != nil {
		return Result{}, fmt.Errorf("save the source of the case file %s: %w", cmd.CaseFileID(), err)
	}
	return Result{Saved: len(files)}, nil
}
