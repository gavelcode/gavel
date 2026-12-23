package create

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	projects repositories.ProjectRepository
}

func NewHandler(projects repositories.ProjectRepository) *Handler {
	if projects == nil {
		panic("create: projects repository must not be nil")
	}
	return &Handler{projects: projects}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}

	key, err := valueobjects.NewKey(cmd.Key())
	if err != nil {
		return Result{}, fmt.Errorf("new project: %w", err)
	}
	name, err := valueobjects.NewName(cmd.Name())
	if err != nil {
		return Result{}, fmt.Errorf("new project: %w", err)
	}
	targetPattern := valueobjects.WholeRepository()
	if requested := cmd.TargetPattern(); requested != "" {
		targetPattern, err = valueobjects.NewTargetPattern(requested)
		if err != nil {
			return Result{}, fmt.Errorf("new project: %w", err)
		}
	}

	opts := []aggregates.Option{aggregates.RegisteredAt(time.Now().UTC())}
	if requested := cmd.DefaultBranch(); requested != "" {
		branch, err := valueobjects.NewBranch(requested)
		if err != nil {
			return Result{}, fmt.Errorf("new project: %w", err)
		}
		opts = append(opts, aggregates.FollowingBranch(branch))
	}
	project, err := aggregates.NewProject(tenantID, key, name, targetPattern, opts...)
	if err != nil {
		return Result{}, fmt.Errorf("new project: %w", err)
	}

	events := project.Events()
	project.ClearEvents()

	if err := h.projects.Save(ctx, project); err != nil {
		return Result{}, fmt.Errorf("save project: %w", err)
	}

	return Result{
		ProjectID: project.ID().String(),
		Events:    event.EventsFromDomain(events),
	}, nil
}
