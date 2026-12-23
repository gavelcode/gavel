package gavelconfig

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

type WorkspaceConfig struct {
	gavelspace      gavelspaceagg.Gavelspace
	projects        []projectagg.Project
	workspace       workspace.Workspace
	coverageOptions map[string]CoverageOptions
}

func (w WorkspaceConfig) Gavelspace() gavelspaceagg.Gavelspace { return w.gavelspace }

func (w WorkspaceConfig) Projects() []projectagg.Project {
	copied := make([]projectagg.Project, len(w.projects))
	copy(copied, w.projects)
	return copied
}

func (w WorkspaceConfig) Workspace() workspace.Workspace { return w.workspace }

func (w WorkspaceConfig) CoverageOptionsForProject(name string) CoverageOptions {
	return w.coverageOptions[name]
}
