package initworkspace

import (
	"path/filepath"
	"strings"
)

const defaultDeclaration = ".gavel/gavel.yaml"

func target(workspace, configPath string) string {
	if configPath != "" {
		return inWorkspace(workspace, configPath)
	}
	return filepath.Join(workspace, filepath.FromSlash(defaultDeclaration))
}

func inWorkspace(workspace, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(workspace, path)
}

func shown(workspace, path string) string {
	relative, err := filepath.Rel(workspace, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}
