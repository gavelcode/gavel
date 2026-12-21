package removeproject_test

import (
	"context"
	"errors"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/project/projecttest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/removeproject"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestHandlerExecuteSuccessful(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()
	projectID := projectvo.NewProjectID(uuid.New())
	gavelspace := seededGavelspace(t, "monorepo", projectID, "//svc/...")
	gavelspaces.seed(gavelspace)

	handler := removeproject.NewHandler(gavelspaces)
	cmd := mustCommand(t, "monorepo", projectID.String())

	_, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	persisted, err := gavelspaces.FindByName(context.Background(), testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Empty(t, persisted.Projects(), "project ref removed from gavelspace")
}

func TestHandlerExecuteGavelspaceNotFound(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()

	handler := removeproject.NewHandler(gavelspaces)
	cmd := mustCommand(t, "missing", "proj-1")

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteProjectNotInGavelspace(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "monorepo"))
	require.NoError(t, err)
	gavelspaces.seed(gavelspace)

	handler := removeproject.NewHandler(gavelspaces)
	cmd := mustCommand(t, "monorepo", uuid.NewString())

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, gavelspaceagg.ErrProjectNotFound)
}

func TestHandlerExecuteSaveErrorPropagated(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()
	projectID := projectvo.NewProjectID(uuid.New())
	gavelspace := seededGavelspace(t, "monorepo", projectID, "//svc/...")
	gavelspaces.seed(gavelspace)
	gavelspaces.saveErr = errors.New("disk full")

	handler := removeproject.NewHandler(gavelspaces)
	cmd := mustCommand(t, "monorepo", projectID.String())

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteInvalidProjectIDRejected(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "monorepo"))
	require.NoError(t, err)
	gavelspaces.seed(gavelspace)

	handler := removeproject.NewHandler(gavelspaces)

	cmd, err := removeproject.NewCommand(testTenant, "monorepo", "valid-id-format")
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err, "non-existent project rejected by domain")
}

func TestHandlerExecuteDrainsRemovedEvent(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()
	projectID := projectvo.NewProjectID(uuid.New())
	gavelspace := seededGavelspace(t, "monorepo", projectID, "//svc/...")
	gavelspace.ClearEvents()
	gavelspaces.seed(gavelspace)

	handler := removeproject.NewHandler(gavelspaces)
	result, err := handler.Execute(context.Background(), mustCommand(t, "monorepo", projectID.String()))
	require.NoError(t, err)

	require.Len(t, result.Events, 1, "ProjectRemoved event drained to caller")
	assert.Equal(t, gavelspaceagg.EventNameProjectRemoved, result.Events[0].Name)

	persisted, err := gavelspaces.FindByName(context.Background(), testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Empty(t, persisted.Events(), "events drained before persistence; not retained")
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { removeproject.NewHandler(nil) })
}

func mustCommand(t *testing.T, gavelspaceName, projectID string) removeproject.Command {
	t.Helper()
	cmd, err := removeproject.NewCommand(testTenant, gavelspaceName, projectID)
	require.NoError(t, err)
	return cmd
}

func seededGavelspace(t *testing.T, name string, projectID projectvo.ProjectID, targetPattern string) gavelspaceagg.Gavelspace {
	t.Helper()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, name))
	require.NoError(t, err)
	ref, err := gavelspacevo.NewProjectRef(projectID, projecttest.TargetPattern(t, targetPattern))
	require.NoError(t, err)
	require.NoError(t, gavelspace.AddProject(ref, time.Now().UTC()))
	return gavelspace
}

func TestHandlerExecuteInvalidTenant(t *testing.T) {
	gavelspaces := newFakeGavelspaceRepo()
	handler := removeproject.NewHandler(gavelspaces)
	cmd, err := removeproject.NewCommand("not-a-uuid", "monorepo", uuid.NewString())
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tenant id")
}
