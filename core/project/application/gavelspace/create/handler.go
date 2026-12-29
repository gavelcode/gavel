package create

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/platform/application/event"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

type Handler struct {
	gavelspaces repositories.GavelspaceRepository
}

func NewHandler(gavelspaces repositories.GavelspaceRepository) *Handler {
	if gavelspaces == nil {
		panic("create: gavelspaces repository must not be nil")
	}
	return &Handler{gavelspaces: gavelspaces}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	gavelspace, err := gavelspaceagg.NewGavelspace(cmd.TenantID(), cmd.Name(), time.Now().UTC())
	if err != nil {
		return Result{}, fmt.Errorf("new gavelspace: %w", err)
	}

	events := gavelspace.Events()
	gavelspace.ClearEvents()

	if err := h.gavelspaces.Save(ctx, gavelspace); err != nil {
		return Result{}, fmt.Errorf("save gavelspace: %w", err)
	}
	return Result{
		Name:   gavelspace.ID().String(),
		Events: event.EventsFromDomain(events),
	}, nil
}
