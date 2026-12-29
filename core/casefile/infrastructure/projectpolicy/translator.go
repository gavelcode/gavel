package projectpolicy

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ services.JudgingPolicies = (*Translator)(nil)

type Translator struct {
	policies *getpolicy.Handler
}

func NewTranslator(policies *getpolicy.Handler) *Translator {
	if policies == nil {
		panic("projectpolicy: getpolicy handler must not be nil")
	}
	return &Translator{policies: policies}
}

func (translator *Translator) ForProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (judgingpolicy.Policy, error) {
	query, err := getpolicy.NewQuery(tenantID.String(), projectID.String())
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("policy query: %w", err)
	}
	published, err := translator.policies.Execute(ctx, query)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("get project policy: %w", err)
	}
	policy, err := policyOf(published)
	if err != nil {
		return judgingpolicy.Policy{}, database.Unreadable("policy of project "+projectID.String(), err)
	}
	return policy, nil
}

func policyOf(published getpolicy.Result) (judgingpolicy.Policy, error) {
	gate, err := gateFromRules(published.GateRules)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("build quality gate: %w", err)
	}
	defaultBranch, err := casefilevo.NewBranch(published.DefaultBranch)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("default branch: %w", err)
	}
	former := make([]casefilevo.Branch, 0, len(published.FormerDefaultBranches))
	for _, name := range published.FormerDefaultBranches {
		branch, err := casefilevo.NewBranch(name)
		if err != nil {
			return judgingpolicy.Policy{}, fmt.Errorf("former default branch: %w", err)
		}
		former = append(former, branch)
	}
	policy, err := judgingpolicy.New(defaultBranch, gate, judgingpolicy.WithFormerDefaultBranches(former))
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("judging policy: %w", err)
	}
	return policy, nil
}
