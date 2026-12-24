package installer_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/installer"
)

func TestGavelToolsVersionMatchesModuleBazel(t *testing.T) {
	path, err := runfiles.Rlocation("_main/MODULE.bazel")
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	_, err = installer.NewInstaller().Install(root, []string{"go"})
	require.NoError(t, err)
	installed, err := os.ReadFile(filepath.Join(root, "MODULE.bazel"))
	require.NoError(t, err)

	own := regexp.MustCompile(`bazel_dep\(name = "gavel_tools", version = "([^"]+)"\)`).FindStringSubmatch(string(data))
	require.NotNil(t, own, "MODULE.bazel must declare a gavel_tools bazel_dep")
	pinned := regexp.MustCompile(`bazel_dep\(name = "gavel_tools", version = "([^"]+)"\)`).FindStringSubmatch(string(installed))
	require.NotNil(t, pinned, "install must pin gavel_tools in MODULE.bazel")

	assert.Equal(t, own[1], pinned[1],
		"the gavel_tools version the installer pins must match the gavel_tools version gavel itself depends on in MODULE.bazel")
}
