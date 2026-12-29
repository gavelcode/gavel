package memory

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ getpolicy.Finder = (*PolicyFinder)(nil)

type projectReader interface {
	FindByID(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (projectagg.Project, error)
}

type PolicyFinder struct {
	projects projectReader
}

func NewPolicyFinder(projects projectReader) *PolicyFinder {
	if projects == nil {
		panic("memory: policy finder needs the projects it reads")
	}
	return &PolicyFinder{projects: projects}
}

func (f *PolicyFinder) Policy(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (getpolicy.Result, error) {
	project, err := f.projects.FindByID(ctx, tenantID, projectID)
	if err != nil {
		return getpolicy.Result{}, fmt.Errorf("read the policy of project %s: %w", projectID, err)
	}
	former := project.FormerDefaultBranches()
	formerNames := make([]string, 0, len(former))
	for _, branch := range former {
		formerNames = append(formerNames, branch.String())
	}
	return getpolicy.Result{
		ProjectID:             project.ID().String(),
		Name:                  project.Name().String(),
		DefaultBranch:         project.DefaultBranch().String(),
		FormerDefaultBranches: formerNames,
		GateRules:             getpolicy.GateRulesOf(project.GatePolicy()),
	}, nil
}
