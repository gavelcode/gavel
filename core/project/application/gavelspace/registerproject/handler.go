package registerproject

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/project/application/gavelspace/revisegavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

type Handler struct {
	reviser  *revisegavelspace.Reviser
	projects Projects
}

func NewHandler(gavelspaces repositories.GavelspaceRepository, projects Projects) *Handler {
	if gavelspaces == nil {
		panic("registerproject: gavelspaces repository must not be nil")
	}
	if projects == nil {
		panic("registerproject: projects must not be nil")
	}
	return &Handler{reviser: revisegavelspace.NewReviser(gavelspaces), projects: projects}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	exists, err := h.projects.Exists(ctx, cmd.TenantID(), cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("check that project %s exists: %w", cmd.ProjectID(), err)
	}
	if !exists {
		return Result{}, fmt.Errorf("%w: %s", ErrUnknownProject, cmd.ProjectID())
	}
	revision, err := h.reviser.Revise(ctx, cmd.TenantID(), cmd.GavelspaceID(), func(gavelspace *gavelspaceagg.Gavelspace, now time.Time) (bool, error) {
		if err := gavelspace.Register(cmd.ProjectID(), now); err != nil {
			return false, fmt.Errorf("register project in gavelspace: %w", err)
		}
		return true, nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("register project in gavelspace %s: %w", cmd.GavelspaceID(), err)
	}
	return Result{Events: revision.Events}, nil
}
