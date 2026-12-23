package gavelconfig

import "github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"

type WorkspaceFinder struct{}

func NewWorkspaceFinder() *WorkspaceFinder {
	return &WorkspaceFinder{}
}

func (f *WorkspaceFinder) LoadFromConfig(configPath string) (loadgavelspace.Declaration, error) {
	cfg, err := ParseFile(configPath)
	if err != nil {
		return loadgavelspace.Declaration{}, err
	}
	return loadgavelspace.Declaration{
		Gavelspace: cfg.Gavelspace(),
		Projects:   cfg.Projects(),
		Workspace:  cfg.Workspace(),
	}, nil
}
