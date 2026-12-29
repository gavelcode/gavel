package removeproject

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/project/application/gavelspace/revisegavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

type Handler struct {
	reviser *revisegavelspace.Reviser
}

func NewHandler(gavelspaces repositories.GavelspaceRepository) *Handler {
	if gavelspaces == nil {
		panic("removeproject: gavelspaces repository must not be nil")
	}
	return &Handler{reviser: revisegavelspace.NewReviser(gavelspaces)}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	revision, err := h.reviser.Revise(ctx, cmd.TenantID(), cmd.GavelspaceID(), func(gavelspace *gavelspaceagg.Gavelspace, now time.Time) (bool, error) {
		if err := gavelspace.Remove(cmd.ProjectID(), now); err != nil {
			return false, fmt.Errorf("remove project from gavelspace: %w", err)
		}
		return true, nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("remove project from gavelspace %s: %w", cmd.GavelspaceID(), err)
	}
	return Result{Events: revision.Events}, nil
}
