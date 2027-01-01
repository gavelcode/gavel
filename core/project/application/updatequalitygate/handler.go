package updatequalitygate

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/project/application/reviseproject"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

type Handler struct {
	reviser *reviseproject.Reviser
}

func NewHandler(projects repositories.ProjectRepository) *Handler {
	if projects == nil {
		panic("updatequalitygate: projects repository must not be nil")
	}
	return &Handler{reviser: reviseproject.NewReviser(projects)}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	revision, err := h.reviser.Revise(ctx, cmd.TenantID(), cmd.Target(), projectagg.PartQualityGate, func(project *projectagg.Project, now time.Time) (bool, error) {
		return project.EnforceGate(cmd.GatePolicy(), now)
	})
	if err != nil {
		return Result{}, fmt.Errorf("revise project: %w", err)
	}

	return Result{Events: revision.Events}, nil
}
