package loadgavelspace

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
)

type Declaration struct {
	Gavelspace gavelspaceagg.Gavelspace
	Projects   declaredproject.Projects
	Workspace  workspace.Workspace
}

type Finder interface {
	LoadFromConfig(configPath string) (Declaration, error)
}
