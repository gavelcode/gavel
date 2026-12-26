package getpolicy

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/project/domain/repositories"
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
	project, err := h.projects.FindByID(ctx, q.TenantID(), q.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("load project: %w", err)
	}
	former := project.FormerDefaultBranches()
	formerNames := make([]string, 0, len(former))
	for _, branch := range former {
		formerNames = append(formerNames, branch.String())
	}
	return Result{
		ProjectID:             project.ID().String(),
		Name:                  project.Name().String(),
		DefaultBranch:         project.DefaultBranch().String(),
		FormerDefaultBranches: formerNames,
		GateRules:             gateRulesOf(project.GatePolicy()),
	}, nil
}
