package updatequalitygate

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/model/tenant"
	projectmodel "github.com/usegavel/gavel/core/project/domain/model"
	projectservice "github.com/usegavel/gavel/core/project/domain/service"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	projects projectservice.ProjectRepository
}

func NewHandler(projects projectservice.ProjectRepository) *Handler {
	if projects == nil {
		panic("updatequalitygate: projects repository must not be nil")
	}
	return &Handler{projects: projects}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}

	projectID, err := projectmodel.ParseProjectID(cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
	}

	project, err := h.projects.FindByID(ctx, tenantID, projectID)
	if err != nil {
		return Result{}, fmt.Errorf("load project: %w", err)
	}

	if project.GatePolicy().Equal(cmd.GatePolicy()) {
		return Result{Changed: false}, nil
	}

	project.UpdateGatePolicy(cmd.GatePolicy(), time.Now().UTC())

	events := project.Events()
	project.ClearEvents()

	if err := h.projects.Save(ctx, project); err != nil {
		return Result{}, fmt.Errorf("save project: %w", err)
	}

	return Result{Changed: true, Events: event.EventsFromDomain(events)}, nil
}
