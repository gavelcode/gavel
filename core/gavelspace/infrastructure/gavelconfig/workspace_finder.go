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

func (f *WorkspaceFinder) Load(workspace, explicitConfig string) (loadgavelspace.Found, error) {
	configPath, _ := Locate(workspace, explicitConfig)
	declared, err := ParseFile(configPath)
	if err != nil {
		return loadgavelspace.Found{}, loadgavelspace.NewDeclarationError(configPath, err)
	}
	return loadgavelspace.Found{ConfigPath: configPath, TenantID: tenant.LocalTenantID, Declaration: declared}, nil
}

func Locate(workspace, explicit string) (string, bool) {
	if explicit != "" {
		if absolute, err := filepath.Abs(explicit); err == nil {
			explicit = absolute
		}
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
