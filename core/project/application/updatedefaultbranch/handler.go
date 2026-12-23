package updatedefaultbranch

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
		panic("updatedefaultbranch: projects repository must not be nil")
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
	branch, err := valueobjects.NewBranch(cmd.Branch())
	if err != nil {
		return Result{}, fmt.Errorf("update default branch: %w", err)
	}

	revision, err := h.reviser.Revise(ctx, tenantID, projectID, func(project *aggregates.Project, now time.Time) (bool, error) {
		changed, err := project.FollowDefaultBranch(branch, now)
		if err != nil {
			return false, fmt.Errorf("update default branch: %w", err)
		}
		return changed, nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("revise project: %w", err)
	}
	return Result{Events: revision.Events}, nil
}
