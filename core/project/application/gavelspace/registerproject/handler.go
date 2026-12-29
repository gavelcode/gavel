package registerproject

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/project/application/gavelspace/revisegavelspace"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

type Handler struct {
	reviser *revisegavelspace.Reviser
	keys    *getkeys.Handler
}

func NewHandler(gavelspaces repositories.GavelspaceRepository, keys *getkeys.Handler) *Handler {
	if gavelspaces == nil {
		panic("registerproject: gavelspaces repository must not be nil")
	}
	if keys == nil {
		panic("registerproject: getkeys handler must not be nil")
	}
	return &Handler{reviser: revisegavelspace.NewReviser(gavelspaces), keys: keys}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	exists, err := h.projectExists(ctx, cmd)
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

func (h *Handler) projectExists(ctx context.Context, cmd Command) (bool, error) {
	query, err := getkeys.NewQuery(cmd.TenantID().String(), []string{cmd.ProjectID().String()})
	if err != nil {
		return false, fmt.Errorf("project keys query: %w", err)
	}
	result, err := h.keys.Execute(ctx, query)
	if err != nil {
		return false, fmt.Errorf("keys of project %s: %w", cmd.ProjectID(), err)
	}
	_, found := result.Keys[cmd.ProjectID().String()]
	return found, nil
}
