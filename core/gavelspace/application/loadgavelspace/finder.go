package loadgavelspace

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

type Declaration struct {
	Gavelspace gavelspaceagg.Gavelspace
	Projects   []projectagg.Project
	Workspace  workspace.Workspace
}

type Finder interface {
	LoadFromConfig(configPath string) (Declaration, error)
}
