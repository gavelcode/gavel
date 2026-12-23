package gavelconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
)

func TestWorkspaceFinderLoadFromConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "gavel.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
name: test-mono
projects:
  - name: api
    pattern: //api/...
`), 0644))

	finder := gavelconfig.NewWorkspaceFinder()
	declaration, err := finder.LoadFromConfig(configPath)

	require.NoError(t, err)
	assert.Equal(t, "test-mono", declaration.Gavelspace.ID().String())
	require.Len(t, declaration.Projects, 1)
	assert.Equal(t, "api", declaration.Projects[0].Name())
	assert.Equal(t, "//api/...", declaration.Projects[0].Pattern().String())
	_, planned := declaration.Workspace.PlanOf(declaration.Projects[0].ID())
	assert.True(t, planned)
}

func TestWorkspaceFinderLoadFromConfigReturnsErrorForMissingFile(t *testing.T) {
	finder := gavelconfig.NewWorkspaceFinder()

	_, err := finder.LoadFromConfig("/nonexistent/gavel.yaml")

	require.Error(t, err)
	assert.ErrorIs(t, err, gavelconfig.ErrReadConfig)
}
