package initworkspace

import (
	"path/filepath"
	"strings"
)

const defaultDeclaration = ".gavel/gavel.yaml"

func shown(workspace, path string) string {
	relative, err := filepath.Rel(workspace, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}
