package gavelconfig

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

type WorkspaceFinder struct{}

func NewWorkspaceFinder() *WorkspaceFinder {
	return &WorkspaceFinder{}
}

func (f *WorkspaceFinder) LoadFromConfig(configPath string) (gavelspaceagg.Gavelspace, []projectagg.Project, error) {
	cfg, err := ParseFile(configPath)
	if err != nil {
		return gavelspaceagg.Gavelspace{}, nil, err
	}
	return cfg.Gavelspace(), cfg.Projects(), nil
}
