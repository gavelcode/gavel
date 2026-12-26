package getbaseline

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

type Handler struct {
	policies  services.JudgingPolicies
	baselines Finder
}

func NewHandler(policies services.JudgingPolicies, baselines Finder) *Handler {
	if policies == nil {
		panic("getbaseline: policies must not be nil")
	}
	if baselines == nil {
		panic("getbaseline: baselines finder must not be nil")
	}
	return &Handler{policies: policies, baselines: baselines}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	projectID := query.ProjectID()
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
