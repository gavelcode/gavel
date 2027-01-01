package updatedefaultbranch

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/project/application/reviseproject"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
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
	branch, err := valueobjects.NewBranch(cmd.Branch())
	if err != nil {
		return Result{}, fmt.Errorf("update default branch: %w", err)
	}

	revision, err := h.reviser.Revise(ctx, cmd.TenantID(), cmd.Target(), projectagg.PartDefaultBranch, func(project *projectagg.Project, now time.Time) (bool, error) {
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
