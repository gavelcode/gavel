package gavelconfig

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

type WorkspaceConfig struct {
	gavelspace      gavelspaceagg.Gavelspace
	projects        []projectagg.Project
	coverageOptions map[string]CoverageOptions
	server          ServerConfig
	bazelConfigs    []string
}

func (w WorkspaceConfig) Gavelspace() gavelspaceagg.Gavelspace { return w.gavelspace }

func (w WorkspaceConfig) Projects() []projectagg.Project {
	copied := make([]projectagg.Project, len(w.projects))
	copy(copied, w.projects)
	return copied
}

func (w WorkspaceConfig) CoverageOptionsForProject(name string) CoverageOptions {
	return w.coverageOptions[name]
}

func (w WorkspaceConfig) Server() ServerConfig { return w.server }

func (w WorkspaceConfig) BazelConfigs() []string {
	copied := make([]string, len(w.bazelConfigs))
	copy(copied, w.bazelConfigs)
	return copied
}
