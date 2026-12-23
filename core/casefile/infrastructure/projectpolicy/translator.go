package projectpolicy

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ services.JudgingPolicies = (*Translator)(nil)

type Translator struct {
	policies        *getpolicy.Handler
	demandsEvidence bool
}

type Option func(*Translator)

func DemandingEvidence() Option {
	return func(translator *Translator) { translator.demandsEvidence = true }
}

func NewTranslator(policies *getpolicy.Handler, opts ...Option) *Translator {
	if policies == nil {
		panic("projectpolicy: getpolicy handler must not be nil")
	}
	translator := &Translator{policies: policies}
	for _, opt := range opts {
		opt(translator)
	}
	return translator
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
	gate, err := gateFromRules(published.GateRules)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("build quality gate: %w", err)
	}
	if translator.demandsEvidence {
		gate = gate.DemandingEvidence()
	}
	defaultBranch, err := casefilevo.NewBranch(published.DefaultBranch)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("default branch: %w", err)
	}
	policy, err := judgingpolicy.New(defaultBranch, gate)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("judging policy: %w", err)
	}
	return policy, nil
}
