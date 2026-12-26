package loadgavelspace

import (
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Declaration struct {
	ConfigPath string
	TenantID   tenant.TenantID
	Name       valueobjects.GavelspaceID
	Projects   declaredproject.Projects
	Workspace  workspace.Workspace
}

type Finder interface {
	Load(workspace, explicitConfig string) (Declaration, error)
}
