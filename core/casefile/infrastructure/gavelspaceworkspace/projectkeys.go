package gavelspaceworkspace

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
)

type ProjectKeys struct {
	load      *loaddeclaration.Handler
	workspace func() (string, error)
}

func NewProjectKeys(load *loaddeclaration.Handler, workspace func() (string, error)) *ProjectKeys {
	if load == nil {
		panic("gavelspaceworkspace: loaddeclaration handler must not be nil")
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
	query, err := loaddeclaration.NewQuery(root)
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
