package appintegration_test

import (
	"context"
	"testing"

	"github.com/usegavel/gavel/core/project/application/getkeys"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelspacecreate "github.com/usegavel/gavel/core/project/application/gavelspace/create"
	"github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	"github.com/usegavel/gavel/core/project/application/gavelspace/removeproject"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	memgavelspace "github.com/usegavel/gavel/core/project/infrastructure/memory"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func mustCreateGavelspace(t *testing.T, repo *memgavelspace.GavelspaceRepository, name string) string {
	t.Helper()
	ctx := context.Background()

	handler := gavelspacecreate.NewHandler(repo)
	cmd, err := gavelspacecreate.NewCommand(testTenant, name)
	require.NoError(t, err)

	result, err := handler.Execute(ctx, cmd)
	require.NoError(t, err)
	require.NotEmpty(t, result.Name)

	return result.Name
}

func knownProject(t *testing.T, projectID string) *projecttest.KnownProjects {
	t.Helper()
	id, err := projectvo.ParseProjectID(projectID)
	require.NoError(t, err)
	return projecttest.NewKnownProjects(id)
}

func TestGavelspaceLifecycle_CreateAndRetrieve(t *testing.T) {
	ctx := context.Background()
	repo := memgavelspace.NewGavelspaceRepository()

	handler := gavelspacecreate.NewHandler(repo)
	cmd, err := gavelspacecreate.NewCommand(testTenant, "my-monorepo")
	require.NoError(t, err)

	result, err := handler.Execute(ctx, cmd)
	require.NoError(t, err)
	require.NotEmpty(t, result.Name)
	assert.Equal(t, "my-monorepo", result.Name)

	gsID, err := gavelspacevo.NewGavelspaceID("my-monorepo")
	require.NoError(t, err)

	found, err := repo.FindByName(ctx, testTenantID, gsID)
	require.NoError(t, err)

	assert.Equal(t, "my-monorepo", found.ID().String())
	assert.Empty(t, found.Projects())
}

func TestGavelspaceLifecycle_RegisterProject(t *testing.T) {
	ctx := context.Background()
	gsRepo := memgavelspace.NewGavelspaceRepository()
	projRepo := memproject.NewProjectRepository()

	gsName := mustCreateGavelspace(t, gsRepo, "register-gs")
	projectID := mustCreateProject(t, projRepo, "register-proj")

	regHandler := registerproject.NewHandler(gsRepo, getkeys.NewHandler(knownProject(t, projectID)))
	regCmd, err := registerproject.NewCommand(testTenant, gsName, projectID)
	require.NoError(t, err)

	_, err = regHandler.Execute(ctx, regCmd)
	require.NoError(t, err)

	gsID, err := gavelspacevo.NewGavelspaceID(gsName)
	require.NoError(t, err)

	found, err := gsRepo.FindByName(ctx, testTenantID, gsID)
	require.NoError(t, err)

	projects := found.Projects()
	require.Len(t, projects, 1)
	assert.Equal(t, projectID, projects[0].String())
}

func TestGavelspaceLifecycle_RegisterAndRemoveProject(t *testing.T) {
	ctx := context.Background()
	gsRepo := memgavelspace.NewGavelspaceRepository()
	projRepo := memproject.NewProjectRepository()

	gsName := mustCreateGavelspace(t, gsRepo, "remove-gs")
	projectID := mustCreateProject(t, projRepo, "remove-proj")

	regHandler := registerproject.NewHandler(gsRepo, getkeys.NewHandler(knownProject(t, projectID)))
	regCmd, err := registerproject.NewCommand(testTenant, gsName, projectID)
	require.NoError(t, err)
	_, err = regHandler.Execute(ctx, regCmd)
	require.NoError(t, err)

	rmHandler := removeproject.NewHandler(gsRepo)
	rmCmd, err := removeproject.NewCommand(testTenant, gsName, projectID)
	require.NoError(t, err)
	_, err = rmHandler.Execute(ctx, rmCmd)
	require.NoError(t, err)

	gsID, err := gavelspacevo.NewGavelspaceID(gsName)
	require.NoError(t, err)

	found, err := gsRepo.FindByName(ctx, testTenantID, gsID)
	require.NoError(t, err)

	assert.Empty(t, found.Projects())
}

func TestGavelspaceLifecycle_RejectDuplicateRegistration(t *testing.T) {
	ctx := context.Background()
	gsRepo := memgavelspace.NewGavelspaceRepository()
	projRepo := memproject.NewProjectRepository()

	gsName := mustCreateGavelspace(t, gsRepo, "dup-gs")
	projectID := mustCreateProject(t, projRepo, "dup-proj")

	regHandler := registerproject.NewHandler(gsRepo, getkeys.NewHandler(knownProject(t, projectID)))

	regCmd, err := registerproject.NewCommand(testTenant, gsName, projectID)
	require.NoError(t, err)
	_, err = regHandler.Execute(ctx, regCmd)
	require.NoError(t, err)

	dupCmd, err := registerproject.NewCommand(testTenant, gsName, projectID)
	require.NoError(t, err)
	_, err = regHandler.Execute(ctx, dupCmd)
	require.Error(t, err, "registering the same project twice must fail")
}
