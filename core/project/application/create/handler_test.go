package create_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestHandlerExecuteSuccessful(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := create.NewHandler(projects)

	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern("//backend/..."))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.NotEmpty(t, result.ProjectID)
	assert.Equal(t, 1, projects.count())
}

func TestHandlerExecuteAnnouncesTheRegistrationOfTheProject(t *testing.T) {
	handler := create.NewHandler(newFakeProjectRepo())
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service")
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	assert.Equal(t, "project.registered", result.Events[0].Name)
	assert.False(t, result.Events[0].OccurredAt.IsZero())
}

func TestHandlerExecuteWithoutTargetPatternCoversTheWholeRepository(t *testing.T) {
	projects := newFakeProjectRepo()
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service")
	require.NoError(t, err)

	_, err = create.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	stored := projects.only(t)
	assert.Equal(t, "//...", stored.Pattern().String())
}

func TestNewCommandRejectsEmptyTargetPattern(t *testing.T) {
	_, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern(""))
	require.Error(t, err)
	assert.ErrorIs(t, err, create.ErrInvalidCommand)
}

func TestNewCommandRejectsWhitespaceTargetPattern(t *testing.T) {
	_, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern("   "))
	require.Error(t, err)
	assert.ErrorIs(t, err, create.ErrInvalidCommand)
}

func TestHandlerExecuteSaveError(t *testing.T) {
	projects := newFakeProjectRepo()
	projects.saveErr = errors.New("disk full")
	handler := create.NewHandler(projects)

	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern("//backend/..."))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteNewProjectValidationError(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := create.NewHandler(projects)

	cmd, err := create.NewCommand(testTenant.String(), "UPPER_CASE", "Backend", create.WithTargetPattern("//backend/..."))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Equal(t, 0, projects.count())
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { create.NewHandler(nil) })
}

func TestHandlerExecuteFollowsTheRequestedDefaultBranch(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := create.NewHandler(projects)
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern("//backend/..."), create.WithDefaultBranch("master"))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	projectID, err := valueobjects.ParseProjectID(result.ProjectID)
	require.NoError(t, err)
	stored, err := projects.FindByID(context.Background(), testTenant, projectID)
	require.NoError(t, err)
	assert.Equal(t, "master", stored.DefaultBranch().String())
	require.Len(t, result.Events, 1, "the branch a project is born with is not a change of its own")
	assert.Equal(t, "project.registered", result.Events[0].Name)
}

func TestHandlerExecuteKeepsMainWhenNoDefaultBranchIsRequested(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := create.NewHandler(projects)
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern("//backend/..."))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	projectID, err := valueobjects.ParseProjectID(result.ProjectID)
	require.NoError(t, err)
	stored, err := projects.FindByID(context.Background(), testTenant, projectID)
	require.NoError(t, err)
	assert.Equal(t, "main", stored.DefaultBranch().String())
}

func TestHandlerExecuteRejectsAnInvalidDefaultBranch(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := create.NewHandler(projects)
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithTargetPattern("//backend/..."), create.WithDefaultBranch("bad..name"))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.Equal(t, 0, projects.count())
}
