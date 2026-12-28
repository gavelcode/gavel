package gavelspaceworkspace_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/installer"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectregistry"
	"github.com/usegavel/gavel/core/project/application/create"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

var _ listserverruns.ProjectKeys = (*gavelspaceworkspace.ProjectKeys)(nil)

const namedProjects = `
name: my-monorepo
projects:
  - name: My Project
    pattern: //my/...
  - name: web
    pattern: //web/...
`

func projectKeysOver(workspace func() (string, error)) *gavelspaceworkspace.ProjectKeys {
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	return gavelspaceworkspace.NewProjectKeys(loadgavelspace.NewHandler(gavelconfig.NewWorkspaceFinder(), registry, installer.NewInstaller()), workspace)
}

func workspaceWith(t *testing.T, relativeConfig, data string) func() (string, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, relativeConfig)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	return func() (string, error) { return dir, nil }
}

func TestProjectKeysPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { gavelspaceworkspace.NewProjectKeys(nil, func() (string, error) { return "", nil }) })
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	assert.Panics(t, func() {
		gavelspaceworkspace.NewProjectKeys(loadgavelspace.NewHandler(gavelconfig.NewWorkspaceFinder(), registry, installer.NewInstaller()), nil)
	})
}

func TestKeyOfGivesTheKeyOfTheProjectDeclaredWithThatName(t *testing.T) {
	keys := projectKeysOver(workspaceWith(t, ".gavel/gavel.yaml", namedProjects))

	key, found, err := keys.KeyOf(context.Background(), "My Project")

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "my-project", key)
}

func TestKeyOfReadsGavelYamlAtTheRootOfTheWorkspaceToo(t *testing.T) {
	keys := projectKeysOver(workspaceWith(t, "gavel.yaml", namedProjects))

	key, found, err := keys.KeyOf(context.Background(), "web")

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "web", key)
}

func TestKeyOfFindsNothingForANameNotDeclared(t *testing.T) {
	keys := projectKeysOver(workspaceWith(t, ".gavel/gavel.yaml", namedProjects))

	_, found, err := keys.KeyOf(context.Background(), "my-project")

	require.NoError(t, err)
	assert.False(t, found)
}

func TestKeyOfReportsAGavelYamlThatCannotBeRead(t *testing.T) {
	keys := projectKeysOver(workspaceWith(t, ".gavel/gavel.yaml", "projects: [not: valid"))

	_, found, err := keys.KeyOf(context.Background(), "web")

	require.Error(t, err)
	assert.False(t, found)
}

func TestKeyOfReportsAWorkspaceThatCannotBeFound(t *testing.T) {
	cause := errors.New("not in a workspace")
	keys := projectKeysOver(func() (string, error) { return "", cause })

	_, found, err := keys.KeyOf(context.Background(), "web")

	require.ErrorIs(t, err, cause)
	assert.False(t, found)
}
