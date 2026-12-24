package updatelanguages

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/project/application/reviseproject"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

type Handler struct {
	reviser *reviseproject.Reviser
}

func NewHandler(projects repositories.ProjectRepository) *Handler {
	if projects == nil {
		panic("updatelanguages: projects repository must not be nil")
	}
	return &Handler{reviser: reviseproject.NewReviser(projects)}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	revision, err := h.reviser.Revise(ctx, cmd.TenantID(), cmd.ProjectID(), func(project *aggregates.Project, now time.Time) (bool, error) {
		return project.AdoptLanguages(cmd.Languages(), now)
	})
	if err != nil {
		return Result{}, fmt.Errorf("revise project: %w", err)
	}

	return Result{Events: revision.Events}, nil
}
