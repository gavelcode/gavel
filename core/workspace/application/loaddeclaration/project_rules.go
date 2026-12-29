package loaddeclaration

import (
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

type ProjectDraft struct {
	Key           string
	DefaultBranch string
	Languages     []string
	GateRules     []GateRuleView
}

type ProjectRules interface {
	Preview(tenantID tenant.TenantID, declared declaredproject.Project) (ProjectDraft, error)
}
