package getbaseline

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/application/projectids"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

type Handler struct {
	policies    services.JudgingPolicies
	baselines   Finder
	projects    projectids.ProjectIDs
	gavelspaces checkgavelspace.Checker
}

func NewHandler(policies services.JudgingPolicies, baselines Finder, projects projectids.ProjectIDs, gavelspaces checkgavelspace.Checker) *Handler {
	if policies == nil {
		panic("getbaseline: policies must not be nil")
	}
	if baselines == nil {
		panic("getbaseline: baselines finder must not be nil")
	}
	if projects == nil {
		panic("getbaseline: projects must not be nil")
	}
	if gavelspaces == nil {
		panic("getbaseline: gavelspace check must not be nil")
	}
	return &Handler{policies: policies, baselines: baselines, projects: projects, gavelspaces: gavelspaces}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	projectID := query.ProjectID()
	if !query.ProjectKey().IsZero() {
		var err error
		projectID, err = h.projects.IDOf(ctx, tenantID, query.ProjectKey())
		if err != nil {
			return Result{}, fmt.Errorf("id of project %s: %w", query.ProjectKey(), err)
		}
	}
	if name, given := query.Gavelspace(); given {
		check, err := checkgavelspace.NewQuery(tenantID.String(), projectID.String(), name)
		if err != nil {
			return Result{}, fmt.Errorf("gavelspace of the baseline asked: %w", err)
		}
		if err := h.gavelspaces.Execute(ctx, check); err != nil {
			return Result{}, fmt.Errorf("check the gavelspace of the baseline asked: %w", err)
		}
	}
	policy, err := h.policies.ForProject(ctx, tenantID, projectID)
	if err != nil {
		return Result{}, fmt.Errorf("load project policy: %w", err)
	}

	branches := policy.ReferenceBranches()
	if strings.TrimSpace(query.Branch()) != "" {
		own, err := casefilevo.NewBranch(query.Branch())
		if err != nil {
			return Result{}, fmt.Errorf("branch: %w", err)
		}
		branches = append([]casefilevo.Branch{own}, branches...)
	}

	reference, found, err := h.baselines.Find(ctx, tenantID, projectID, branches...)
	if err != nil {
		return Result{}, fmt.Errorf("find baseline: %w", err)
	}
	if !found {
		return Result{Fingerprints: []string{}, FingerprintsBySubtype: map[string][]string{}, ArchIDs: []string{}}, nil
	}
	return reference, nil
}
