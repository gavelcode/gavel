package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
)

var errUnreadable = errors.New("cannot be read")

func (i *Installer) VerifyUnreadable(workspacePath string) ([]string, error) {
	var issues []string
	add := func(text string) {
		if !slices.Contains(issues, text) {
			issues = append(issues, text)
		}
	}
	unreadable := func(file string) bool {
		_, err := os.ReadFile(filepath.Join(workspacePath, file))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			add(fmt.Sprintf("read %s: %s", file, err))
			return true
		}
		return false
	}
	bazelrcUnreadable := unreadable(".bazelrc")
	moduleUnreadable := unreadable("MODULE.bazel")
	if _, err := lintConfigDeclared(workspacePath); err != nil {
		add(err.Error())
	}
	if !bazelrcUnreadable {
		for _, registry := range []string{gavelRegistryURL, bcrRegistryURL} {
			if _, err := registryDeclared(workspacePath, registry); err != nil {
				add(fmt.Sprintf("the registries cannot be checked, because a .bazelrc cannot be read: %s", err))
				break
			}
		}
	}
	if _, err := os.Stat(filepath.Join(workspacePath, "MODULE.bazel")); err == nil && !moduleUnreadable {
		if _, err := moduledeps.Declarations(workspacePath); err != nil {
			add(fmt.Sprintf("the module files cannot be read, so the declared dependencies are unknown: %s", err))
		}
	}
	return issues, nil
}
