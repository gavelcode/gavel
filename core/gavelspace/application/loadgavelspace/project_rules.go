package loadgavelspace

import (
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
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
