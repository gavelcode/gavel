package gavelconfig

import (
	"os"
	"path/filepath"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type WorkspaceFinder struct{}

func NewWorkspaceFinder() *WorkspaceFinder {
	return &WorkspaceFinder{}
}

func (f *WorkspaceFinder) Load(workspace, explicitConfig string) (loadgavelspace.Declaration, error) {
	configPath := locate(workspace, explicitConfig)
	cfg, err := ParseFile(configPath)
	if err != nil {
		return loadgavelspace.Declaration{}, err
	}
	return loadgavelspace.Declaration{
		ConfigPath: configPath,
		TenantID:   tenant.LocalTenantID,
		Name:       cfg.Name(),
		Projects:   cfg.Projects(),
		Workspace:  cfg.Workspace(),
	}, nil
}

func locate(workspace, explicit string) string {
	if explicit != "" {
		return explicit
	}
	inside := filepath.Join(workspace, ".gavel", "gavel.yaml")
	if _, err := os.Stat(inside); err == nil {
		return inside
	}
	atRoot := filepath.Join(workspace, "gavel.yaml")
	if _, err := os.Stat(atRoot); err == nil {
		return atRoot
	}
	return inside
}
