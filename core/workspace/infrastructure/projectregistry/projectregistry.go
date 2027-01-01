package projectregistry

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

var (
	_ loaddeclaration.ProjectRules     = (*Registry)(nil)
	_ registerdeclared.ProjectRegistry = (*Registry)(nil)
)

type Registry struct {
	create *create.Handler
}

func New(create *create.Handler) *Registry {
	if create == nil {
		panic("projectregistry: create handler must not be nil")
	}
	return &Registry{create: create}
}

func (r *Registry) Register(ctx context.Context, tenantID tenant.TenantID, declared declaredproject.Project) (registerdeclared.Registered, error) {
	cmd, err := commandOf(tenantID, declared)
	if err != nil {
		return registerdeclared.Registered{}, err
	}
	result, err := r.create.Execute(ctx, cmd)
	if err != nil {
		return registerdeclared.Registered{}, translate(err, declared)
	}
	return registerdeclared.Registered{ID: result.ProjectID, Key: cmd.Key()}, nil
}

func (r *Registry) Preview(tenantID tenant.TenantID, declared declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	cmd, err := commandOf(tenantID, declared)
	if err != nil {
		return loaddeclaration.ProjectDraft{}, err
	}
	draft, err := create.Preview(cmd)
	if err != nil {
		return loaddeclaration.ProjectDraft{}, translate(err, declared)
	}
	return loaddeclaration.ProjectDraft{
		Key:           draft.Key,
		DefaultBranch: draft.DefaultBranch,
		Languages:     draft.Languages,
		GateRules:     gateRuleViews(draft.GateRules, declared.Gate()),
	}, nil
}

func commandOf(tenantID tenant.TenantID, declared declaredproject.Project) (create.Command, error) {
	opts := []create.Option{
		create.WithTargetPattern(declared.Pattern().String()),
		create.WithGate(gateInputOf(declared.Gate())),
	}
	if branch, declaredBranch := declared.DefaultBranch(); declaredBranch {
		opts = append(opts, create.WithDefaultBranch(branch))
	}
	if languages := declared.Languages(); len(languages) > 0 {
		opts = append(opts, create.WithLanguages(languages))
	}
	cmd, err := create.NewCommand(tenantID.String(), declared.Key(), declared.Name(), opts...)
	if err != nil {
		return create.Command{}, translate(err, declared)
	}
	return cmd, nil
}

func gateRuleViews(rules []create.GateRule, declared []declaredproject.GateRule) []loaddeclaration.GateRuleView {
	if len(rules) == 0 {
		return nil
	}
	views := make([]loaddeclaration.GateRuleView, 0, len(rules))
	for index, rule := range rules {
		view := loaddeclaration.GateRuleView{
			Subtype:     rule.Subtype,
			Strategy:    rule.Strategy,
			Thresholds:  rule.Thresholds,
			Forbidden:   rule.Forbidden,
			MinResolved: rule.MinResolved,
			MinDelta:    rule.MinDelta,
		}
		if len(declared) == len(rules) {
			view.Rule = string(declared[index].Kind())
			view.Written = writtenLimits(declared[index])
		}
		views = append(views, view)
	}
	return views
}
