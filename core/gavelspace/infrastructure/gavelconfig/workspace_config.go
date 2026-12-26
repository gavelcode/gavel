package gavelconfig

import (
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
)

type WorkspaceConfig struct {
	name      gavelspacevo.GavelspaceID
	projects  declaredproject.Projects
	workspace workspace.Workspace
}

func (w WorkspaceConfig) Name() gavelspacevo.GavelspaceID    { return w.name }
func (w WorkspaceConfig) Projects() declaredproject.Projects { return w.projects }
func (w WorkspaceConfig) Workspace() workspace.Workspace     { return w.workspace }
