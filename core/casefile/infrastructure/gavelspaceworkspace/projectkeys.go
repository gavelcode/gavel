package gavelspaceworkspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
)

type ProjectKeys struct {
	load      *loadgavelspace.Handler
	workspace func() (string, error)
}

func NewProjectKeys(load *loadgavelspace.Handler, workspace func() (string, error)) *ProjectKeys {
	if load == nil {
		panic("gavelspaceworkspace: loadgavelspace handler must not be nil")
	}
	if workspace == nil {
		panic("gavelspaceworkspace: workspace resolver must not be nil")
	}
	return &ProjectKeys{load: load, workspace: workspace}
}

func (k *ProjectKeys) KeyOf(ctx context.Context, name string) (string, bool, error) {
	root, err := k.workspace()
	if err != nil {
		return "", false, fmt.Errorf("find the workspace: %w", err)
	}
	query, err := loadgavelspace.NewQuery(configPathIn(root), loadgavelspace.WithWorkspace(root))
	if err != nil {
		return "", false, fmt.Errorf("read the projects of gavel.yaml: %w", err)
	}
	loaded, err := k.load.Execute(ctx, query)
	if err != nil {
		return "", false, fmt.Errorf("read the projects of gavel.yaml: %w", err)
	}
	for _, project := range loaded.View.Projects {
		if project.Name == name {
			return project.Key, true, nil
		}
	}
	return "", false, nil
}

func configPathIn(root string) string {
	inside := filepath.Join(root, ".gavel", "gavel.yaml")
	if _, err := os.Stat(inside); err == nil {
		return inside
	}
	atRoot := filepath.Join(root, "gavel.yaml")
	if _, err := os.Stat(atRoot); err == nil {
		return atRoot
	}
	return inside
}
