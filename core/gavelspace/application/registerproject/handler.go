package registerproject

import (
	"context"
	"fmt"
	"time"

	gavelspacerepo "github.com/usegavel/gavel/core/gavelspace/domain/repositories"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	gavelspaces gavelspacerepo.GavelspaceRepository
}

func NewHandler(gavelspaces gavelspacerepo.GavelspaceRepository) *Handler {
	if gavelspaces == nil {
		panic("registerproject: gavelspaces repository must not be nil")
	}
	return &Handler{gavelspaces: gavelspaces}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	gavelspace, err := h.gavelspaces.FindByName(ctx, cmd.TenantID(), cmd.GavelspaceID())
	if err != nil {
		return Result{}, fmt.Errorf("load gavelspace: %w", err)
	}

	targetPattern, err := projectvo.NewTargetPattern(cmd.TargetPattern())
	if err != nil {
		return Result{}, fmt.Errorf("new project ref: %w", err)
	}

	ref, err := gavelspacevo.NewProjectRef(cmd.ProjectID(), targetPattern)
	if err != nil {
		return Result{}, fmt.Errorf("new project ref: %w", err)
	}

	if err := gavelspace.AddProject(ref, time.Now().UTC()); err != nil {
		return Result{}, fmt.Errorf("add project to gavelspace: %w", err)
	}

	events := gavelspace.Events()
	gavelspace.ClearEvents()

	if err := h.gavelspaces.Save(ctx, gavelspace); err != nil {
		return Result{}, fmt.Errorf("save gavelspace: %w", err)
	}

	return Result{Events: event.EventsFromDomain(events)}, nil
}
