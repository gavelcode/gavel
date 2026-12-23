package adoptinitialgate

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/reviseproject"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	reviser *reviseproject.Reviser
}

func NewHandler(projects repositories.ProjectRepository) *Handler {
	if projects == nil {
		panic("adoptinitialgate: projects repository must not be nil")
	}
	return &Handler{reviser: reviseproject.NewReviser(projects)}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectID, err := valueobjects.ParseProjectID(cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
	}

	revision, err := h.reviser.Revise(ctx, tenantID, projectID, func(project *aggregates.Project, now time.Time) (bool, error) {
		if err := project.AdoptInitialGate(cmd.GatePolicy(), now); err != nil {
			return false, fmt.Errorf("adopt initial gate: %w", err)
		}
		return true, nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("revise project: %w", err)
	}
	return Result{Events: revision.Events}, nil
}
