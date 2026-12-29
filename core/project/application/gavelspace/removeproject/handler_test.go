package removeproject_test

import (
	"context"
	"errors"
	"testing"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/removeproject"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

func mustCommand(t *testing.T, name string, project projectvo.ProjectID) removeproject.Command {
	t.Helper()
	cmd, err := removeproject.NewCommand(testTenant, name, project.String())
	require.NoError(t, err)
	return cmd
}

func TestHandlerRemovesTheProjectAndKeepsTheOthers(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	removed, kept := projectvo.NewProjectID(uuid.New()), projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenantID, "monorepo", removed, kept)

	result, err := removeproject.NewHandler(repo).Execute(context.Background(), mustCommand(t, "monorepo", removed))

	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	assert.Equal(t, gavelspaceagg.EventNameProjectRemoved, result.Events[0].Name)
	stored, err := repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "monorepo"))
	require.NoError(t, err)
	require.Len(t, stored.Projects(), 1)
	assert.True(t, kept.Equal(stored.Projects()[0]))
}

func TestHandlerGavelspaceNotFound(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()

	_, err := removeproject.NewHandler(repo).Execute(context.Background(), mustCommand(t, "missing", projectvo.NewProjectID(uuid.New())))

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestHandlerProjectNotInGavelspace(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "monorepo")

	_, err := removeproject.NewHandler(repo).Execute(context.Background(), mustCommand(t, "monorepo", projectvo.NewProjectID(uuid.New())))

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectNotRegistered)
}

func TestHandlerReadsAgainWhenTheGavelspaceChangedMeanwhile(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenantID, "monorepo", project)
	repo.ConflictOnNextSaves(1)

	_, err := removeproject.NewHandler(repo).Execute(context.Background(), mustCommand(t, "monorepo", project))

	require.NoError(t, err)
	assert.Equal(t, 2, repo.SaveAttempts())
}

func TestHandlerSaveErrorPropagated(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenantID, "monorepo", project)
	repo.SaveErr = errors.New("disk full")

	_, err := removeproject.NewHandler(repo).Execute(context.Background(), mustCommand(t, "monorepo", project))

	require.ErrorContains(t, err, "disk full")
}

func TestNewHandlerRejectsNilDependency(t *testing.T) {
	assert.Panics(t, func() { removeproject.NewHandler(nil) })
}
