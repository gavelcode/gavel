package judgeworkspace_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

type osFiles struct{}

func (osFiles) ResolveLinks(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve links of %s: %w", path, err)
	}
	return resolved, nil
}

func (osFiles) KindOf(path string) (judgeworkspace.FileKind, error) {
	info, err := os.Stat(path)
	if err != nil {
		return judgeworkspace.KindFile, fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return judgeworkspace.KindDirectory, nil
	}
	return judgeworkspace.KindFile, nil
}
