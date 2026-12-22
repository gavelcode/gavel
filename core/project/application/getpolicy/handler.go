package getpolicy

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	projects repositories.ProjectRepository
}

func NewHandler(projects repositories.ProjectRepository) *Handler {
	if projects == nil {
		panic("getpolicy: projects repository must not be nil")
	}
	return &Handler{projects: projects}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(q.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectID, err := valueobjects.ParseProjectID(q.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
	}
	project, err := h.projects.FindByID(ctx, tenantID, projectID)
	if err != nil {
		return Result{}, fmt.Errorf("load project: %w", err)
	}
	return Result{
		ProjectID:     project.ID().String(),
		Name:          project.Name(),
		DefaultBranch: project.DefaultBranch(),
		GateRules:     gateRulesOf(project.GatePolicy()),
	}, nil
}
