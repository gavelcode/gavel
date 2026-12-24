package loadgavelspace

import "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"

type ProjectDraft struct {
	Key           string
	DefaultBranch string
	Languages     []string
	GateRules     []GateRuleView
}

type ProjectRules interface {
	Preview(tenantID string, declared declaredproject.Project) (ProjectDraft, error)
}
