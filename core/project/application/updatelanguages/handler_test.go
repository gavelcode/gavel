package updatelanguages_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/updatelanguages"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestHandlerExecuteSuccessful(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatelanguages.NewHandler(projects)
	cmd := mustCommand(t, project.ID().String(), []string{"java", "go"}, testTenant.String())

	_, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	langs := persisted.Languages()
	require.Len(t, langs, 2)
	assert.Equal(t, "java", langs[0].String())
	assert.Equal(t, "go", langs[1].String())
}

func TestHandlerExecuteEmptyLanguagesAccepted(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	require.NoError(t, projects.Save(context.Background(), project))

	handler := updatelanguages.NewHandler(projects)
	cmd := mustCommand(t, project.ID().String(), nil, testTenant.String())

	_, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Empty(t, persisted.Languages())
}

func TestHandlerExecuteProjectThatDoesNotExist(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := updatelanguages.NewHandler(projects)
	cmd := mustCommand(t, uuid.NewString(), nil, testTenant.String())

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteProjectNotFound(t *testing.T) {
	projects := newFakeProjectRepo()
	handler := updatelanguages.NewHandler(projects)

	cmd, err := updatelanguages.NewCommand(testTenant.String(), "11111111-1111-1111-1111-111111111111", []string{"go"})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestHandlerExecuteSaveErrorPropagated(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	projects.saveErr = errors.New("disk full")

	handler := updatelanguages.NewHandler(projects)
	cmd := mustCommand(t, project.ID().String(), []string{"go"}, testTenant.String())

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteDrainsEvent(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatelanguages.NewHandler(projects)
	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), []string{"go"}, testTenant.String()))
	require.NoError(t, err)

	require.NotEmpty(t, result.Events, "LanguagesUpdated event drained to caller")
	assert.Equal(t, projectagg.EventNameLanguagesUpdated, result.Events[len(result.Events)-1].Name)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Empty(t, persisted.Events(), "events drained before persistence; not retained")
}

func TestHandlerExecuteWritesNothingWhenTheLanguagesAreTheSame(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := updatelanguages.NewHandler(projects)

	first, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), []string{"java", "go"}, testTenant.String()))
	require.NoError(t, err)
	assert.NotEmpty(t, first.Events)
	savesAfterTheChange := projects.saves

	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), []string{"go", "java", "go"}, testTenant.String()))

	require.NoError(t, err)
	assert.Empty(t, result.Events)
	assert.Empty(t, result.Events)
	assert.Equal(t, savesAfterTheChange, projects.saves)
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { updatelanguages.NewHandler(nil) })
}

func mustCommand(t *testing.T, projectID string, langs []string, tenantID string) updatelanguages.Command {
	t.Helper()
	cmd, err := updatelanguages.NewCommand(tenantID, projectID, langs)
	require.NoError(t, err)
	return cmd
}

func mustProject(t *testing.T) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func TestHandlerExecuteByTheKeyOfTheProject(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	cmd, err := updatelanguages.NewCommandByKey(testTenant.String(), "svc", []string{"go"})
	require.NoError(t, err)

	_, err = updatelanguages.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	require.Len(t, persisted.Languages(), 1)
}

func TestHandlerExecuteByAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	projects := newFakeProjectRepo()
	projects.seed(mustProject(t))
	cmd, err := updatelanguages.NewCommandByKey(testTenant.String(), "other", []string{"go"})
	require.NoError(t, err)

	_, err = updatelanguages.NewHandler(projects).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesWhatCannotBeAKeyAsAProjectThatDoesNotExist(t *testing.T) {
	_, err := updatelanguages.NewCommandByKey(testTenant.String(), "Not A Key", []string{"go"})

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesABlankKey(t *testing.T) {
	_, err := updatelanguages.NewCommandByKey(testTenant.String(), " ", []string{"go"})

	require.ErrorIs(t, err, updatelanguages.ErrInvalidCommand)
}
