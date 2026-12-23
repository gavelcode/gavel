package gavelconfig_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
)

func TestLoadedWorkspaceViewCarriesTheConfiguredDefaultBranch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gavel.yaml")
	data := "name: my-monorepo\ndefault_branch: master\nprojects:\n  - name: backend\n    pattern: //backend/...\n"
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	handler := loadgavelspace.NewHandler(gavelconfig.NewWorkspaceFinder())
	query, err := loadgavelspace.NewQuery(path)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "master", result.View.Projects[0].DefaultBranch)
}
