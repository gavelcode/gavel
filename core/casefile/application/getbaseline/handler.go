package getbaseline

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	policies  services.JudgingPolicies
	baselines repositories.BaselineRepository
}

func NewHandler(policies services.JudgingPolicies, baselines repositories.BaselineRepository) *Handler {
	if policies == nil {
		panic("getbaseline: policies must not be nil")
	}
	if baselines == nil {
		panic("getbaseline: baselines repository must not be nil")
	}
	return &Handler{policies: policies, baselines: baselines}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectID, err := projectvo.ParseProjectID(query.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
	}

	policy, err := h.policies.ForProject(ctx, tenantID, projectID)
	if err != nil {
		return Result{}, fmt.Errorf("load project policy: %w", err)
	}

	branch := policy.DefaultBranch()
	if strings.TrimSpace(query.Branch()) != "" {
		branch, err = casefilevo.NewBranch(query.Branch())
		if err != nil {
			return Result{}, fmt.Errorf("branch: %w", err)
		}
	}

	reference, found, err := services.DefaultBranchBaseline(ctx, h.baselines, tenantID, projectID, branch)
	if err != nil {
		return Result{}, fmt.Errorf("find baseline: %w", err)
	}
	if !found && branch != policy.DefaultBranch() {
		reference, found, err = services.DefaultBranchBaseline(ctx, h.baselines, tenantID, projectID, policy.DefaultBranch())
		if err != nil {
			return Result{}, fmt.Errorf("find default branch baseline: %w", err)
		}
	}
	if !found {
		return Result{Fingerprints: []string{}, ArchIDs: []string{}}, nil
	}
	known := reference.Standing()
	return Result{
		Fingerprints: nonNilStrings(known.Fingerprints()),
		ArchIDs:      nonNilStrings(known.ViolationIDs()),
		ArchKnown:    known.Violations().IsKnown(),
		HasPrevious:  !known.IsEmpty(),
	}, nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
