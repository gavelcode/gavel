package gavelconfig_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
)

const minimalConfig = `
name: test-mono
projects:
  - name: api
    pattern: //api/...
`

func writeAt(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestWorkspaceFinderLoadsTheExplicitPathAndSaysWhichOne(t *testing.T) {
	workspace := t.TempDir()
	explicit := filepath.Join(t.TempDir(), "elsewhere.yaml")
	writeAt(t, explicit, minimalConfig)
	writeAt(t, filepath.Join(workspace, ".gavel", "gavel.yaml"), "name: other\nprojects: []\n")

	found, err := gavelconfig.NewWorkspaceFinder().Load(workspace, explicit)

	require.NoError(t, err)
	assert.Equal(t, "test-mono", found.Declaration.Name().String())
	assert.Equal(t, explicit, found.ConfigPath)
	assert.Equal(t, tenant.LocalTenantID, found.TenantID)
	projects := found.Declaration.Projects().List()
	require.Len(t, projects, 1)
	assert.Equal(t, "//api/...", projects[0].Pattern().String())
}

func TestWorkspaceFinderLooksInsideDotGavelFirstThenAtTheRoot(t *testing.T) {
	both := t.TempDir()
	writeAt(t, filepath.Join(both, ".gavel", "gavel.yaml"), minimalConfig)
	writeAt(t, filepath.Join(both, "gavel.yaml"), "name: at-root\nprojects:\n  - name: x\n    pattern: //x/...\n")
	onlyRoot := t.TempDir()
	writeAt(t, filepath.Join(onlyRoot, "gavel.yaml"), minimalConfig)
	finder := gavelconfig.NewWorkspaceFinder()

	first, err := finder.Load(both, "")
	require.NoError(t, err)
	second, err := finder.Load(onlyRoot, "")
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(both, ".gavel", "gavel.yaml"), first.ConfigPath)
	assert.Equal(t, "test-mono", first.Declaration.Name().String())
	assert.Equal(t, filepath.Join(onlyRoot, "gavel.yaml"), second.ConfigPath)
}

func TestWorkspaceFinderWithoutAFileNamesTheDefaultPlaceInTheError(t *testing.T) {
	workspace := t.TempDir()

	_, err := gavelconfig.NewWorkspaceFinder().Load(workspace, "")

	require.ErrorIs(t, err, gavelconfig.ErrReadConfig)
	assert.Contains(t, err.Error(), filepath.Join(workspace, ".gavel", "gavel.yaml"))
}

func TestWorkspaceFinderReturnsErrorForMissingExplicitFile(t *testing.T) {
	_, err := gavelconfig.NewWorkspaceFinder().Load(t.TempDir(), "/nonexistent/gavel.yaml")

	require.ErrorIs(t, err, gavelconfig.ErrReadConfig)
}

func TestWorkspaceFinderNamesTheFileInEveryError(t *testing.T) {
	cases := map[string]struct {
		content string
		missing bool
	}{
		"a file that is not there":  {missing: true},
		"a file that is not yaml":   {content: "name: [unclosed"},
		"a file the domain refuses": {content: "name: x\nprojects:\n  - name: a\n    pattern: backend\n"},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			path := filepath.Join(workspace, ".gavel", "gavel.yaml")
			if !scenario.missing {
				writeAt(t, path, scenario.content)
			}

			_, err := gavelconfig.NewWorkspaceFinder().Load(workspace, "")

			var fault *loaddeclaration.DeclarationError
			require.ErrorAs(t, err, &fault)
			assert.Equal(t, path, fault.Path())
			assert.Equal(t, scenario.missing, errors.Is(err, fs.ErrNotExist))
		})
	}
}

func TestWorkspaceFinderTakesARelativeExplicitPathFromWhereTheCommandRuns(t *testing.T) {
	workspace := t.TempDir()
	cwd := t.TempDir()
	writeAt(t, filepath.Join(cwd, "ci", "gavel.yaml"), minimalConfig)
	t.Chdir(cwd)
	want, err := filepath.Abs(filepath.Join("ci", "gavel.yaml"))
	require.NoError(t, err)

	found, err := gavelconfig.NewWorkspaceFinder().Load(workspace, filepath.Join("ci", "gavel.yaml"))

	require.NoError(t, err)
	assert.Equal(t, want, found.ConfigPath)
}
