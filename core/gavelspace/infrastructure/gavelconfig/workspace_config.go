package gavelconfig

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
)

type WorkspaceConfig struct {
	gavelspace gavelspaceagg.Gavelspace
	projects   declaredproject.Projects
	workspace  workspace.Workspace
}

func (w WorkspaceConfig) Gavelspace() gavelspaceagg.Gavelspace { return w.gavelspace }

func (w WorkspaceConfig) Projects() declaredproject.Projects { return w.projects }

func (w WorkspaceConfig) Workspace() workspace.Workspace { return w.workspace }
