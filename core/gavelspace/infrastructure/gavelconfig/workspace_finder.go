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
	configPath, _ := Locate(workspace, explicitConfig)
	cfg, err := ParseFile(configPath)
	if err != nil {
		return loadgavelspace.Declaration{}, loadgavelspace.NewDeclarationError(configPath, err)
	}
	return loadgavelspace.Declaration{
		ConfigPath: configPath,
		TenantID:   tenant.LocalTenantID,
		Name:       cfg.Name(),
		Projects:   cfg.Projects(),
		Workspace:  cfg.Workspace(),
	}, nil
}

func Locate(workspace, explicit string) (string, bool) {
	if explicit != "" {
		return explicit, fileExists(explicit)
	}
	inside := filepath.Join(workspace, ".gavel", "gavel.yaml")
	if fileExists(inside) {
		return inside, true
	}
	atRoot := filepath.Join(workspace, "gavel.yaml")
	if fileExists(atRoot) {
		return atRoot, true
	}
	return inside, false
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
