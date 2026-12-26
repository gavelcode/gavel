package deletegavelspace

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/gavelspace/domain/repositories"
)

type Handler struct {
	gavelspaces repositories.GavelspaceRepository
}

func NewHandler(gavelspaces repositories.GavelspaceRepository) *Handler {
	if gavelspaces == nil {
		panic("deletegavelspace: gavelspaces repository must not be nil")
	}
	return &Handler{gavelspaces: gavelspaces}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	if err := h.gavelspaces.Delete(ctx, cmd.TenantID(), cmd.Name()); err != nil {
		return Result{}, fmt.Errorf("delete gavelspace: %w", err)
	}
	return Result{}, nil
}
