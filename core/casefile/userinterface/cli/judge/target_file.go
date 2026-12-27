package judge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func targetFileInWorkspace(workspace, file string) (string, error) {
	if strings.TrimSpace(file) == "" {
		return "", errors.New("target file must not be empty")
	}
	absolute := file
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Join(workspace, absolute)
	}
	absolute = filepath.Clean(absolute)

	relative, inside := relativeToWorkspace(workspace, absolute)
	if !inside {
		return "", fmt.Errorf("target file %s is outside the workspace %s", file, workspace)
	}
	info, err := os.Stat(filepath.Join(workspace, relative))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", fmt.Errorf("target file %s does not exist in the workspace %s", relative, workspace)
	case err != nil:
		return "", fmt.Errorf("target file %s: %w", relative, err)
	case info.IsDir():
		return "", fmt.Errorf("target file %s is a directory, not a file", relative)
	}
	return relative, nil
}

func relativeToWorkspace(workspace, absolute string) (string, bool) {
	roots := []string{filepath.Clean(workspace)}
	if real, err := filepath.EvalSymlinks(workspace); err == nil {
		roots = append(roots, real)
	}
	paths := []string{absolute}
	if realParent, err := filepath.EvalSymlinks(filepath.Dir(absolute)); err == nil {
		paths = append(paths, filepath.Join(realParent, filepath.Base(absolute)))
	}
	for _, root := range roots {
		for _, path := range paths {
			relative, err := filepath.Rel(root, path)
			if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				continue
			}
			return filepath.ToSlash(relative), true
		}
	}
	return "", false
}
