package create

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/repositories"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/application/event"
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
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}

	gavelspaceID, err := valueobjects.NewGavelspaceID(cmd.Name())
	if err != nil {
		return Result{}, fmt.Errorf("new gavelspace: %w", err)
	}

	gavelspace, err := aggregates.NewGavelspace(tenantID, gavelspaceID)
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
