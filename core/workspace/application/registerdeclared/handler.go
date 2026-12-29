package registerdeclared

import (
	"context"
	"fmt"
)

type Handler struct {
	registry ProjectRegistry
}

func NewHandler(registry ProjectRegistry) *Handler {
	if registry == nil {
		panic("registerdeclared: project registry must not be nil")
	}
	return &Handler{registry: registry}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	view := cmd.View()
	for index, declared := range cmd.Declared() {
		registered, err := h.registry.Register(ctx, cmd.TenantID(), declared)
		if err != nil {
			return Result{}, fmt.Errorf("register project %s: %w", declared.Name(), err)
		}
		view.Projects[index].ID = registered.ID
		view.Projects[index].Key = registered.Key
	}
	return Result{View: view}, nil
}
