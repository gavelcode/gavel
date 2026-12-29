package updatedefaultbranch_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func mustProject(t *testing.T) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	return project
}

func mustCommand(t *testing.T, projectID, branch string) updatedefaultbranch.Command {
	t.Helper()
	cmd, err := updatedefaultbranch.NewCommand(testTenant.String(), projectID, branch)
	require.NoError(t, err)
	return cmd
}

func TestHandlerFollowsTheRequestedBranch(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := updatedefaultbranch.NewHandler(projects)

	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), "master"))

	require.NoError(t, err)
	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Equal(t, "master", persisted.DefaultBranch().String())
	require.NotEmpty(t, result.Events)
	assert.Equal(t, projectagg.EventNameDefaultBranchChanged, result.Events[len(result.Events)-1].Name)
}

func TestHandlerIsANoOpForTheBranchAlreadyFollowed(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := updatedefaultbranch.NewHandler(projects)

	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), "main"))

	require.NoError(t, err)
	assert.Empty(t, result.Events)
}

func TestHandlerRejectsAnInvalidBranch(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := updatedefaultbranch.NewHandler(projects)

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), "bad..name"))

	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
	persisted, findErr := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, findErr)
	assert.Equal(t, "main", persisted.DefaultBranch().String())
}

func TestHandlerReportsAnUnknownProject(t *testing.T) {
	handler := updatedefaultbranch.NewHandler(newFakeProjectRepo())

	_, err := handler.Execute(context.Background(), mustCommand(t, "11111111-1111-1111-1111-111111111111", "master"))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestHandlerPropagatesASaveFailure(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	projects.saveErr = errors.New("disk full")
	handler := updatedefaultbranch.NewHandler(projects)

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), "master"))

	require.ErrorIs(t, err, projects.saveErr)
}

func TestNewCommandRejectsBlankFields(t *testing.T) {
	_, err := updatedefaultbranch.NewCommand("", "proj-1", "master")
	require.ErrorIs(t, err, updatedefaultbranch.ErrInvalidCommand)

	_, err = updatedefaultbranch.NewCommand(testTenant.String(), " ", "master")
	require.ErrorIs(t, err, updatedefaultbranch.ErrInvalidCommand)

	_, err = updatedefaultbranch.NewCommand(testTenant.String(), "proj-1", " ")
	require.ErrorIs(t, err, updatedefaultbranch.ErrInvalidCommand)
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { updatedefaultbranch.NewHandler(nil) })
}

func TestHandlerExecuteByTheKeyOfTheProject(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	cmd, err := updatedefaultbranch.NewCommandByKey(testTenant.String(), "svc", "master")
	require.NoError(t, err)

	_, err = updatedefaultbranch.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Equal(t, "master", persisted.DefaultBranch().String())
}

func TestHandlerExecuteByAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	projects := newFakeProjectRepo()
	projects.seed(mustProject(t))
	cmd, err := updatedefaultbranch.NewCommandByKey(testTenant.String(), "other", "master")
	require.NoError(t, err)

	_, err = updatedefaultbranch.NewHandler(projects).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesWhatCannotBeAKeyAsAProjectThatDoesNotExist(t *testing.T) {
	_, err := updatedefaultbranch.NewCommandByKey(testTenant.String(), "Not A Key", "master")

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesABlankKey(t *testing.T) {
	_, err := updatedefaultbranch.NewCommandByKey(testTenant.String(), " ", "master")

	require.ErrorIs(t, err, updatedefaultbranch.ErrInvalidCommand)
}
