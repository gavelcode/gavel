package adoptinitialgate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func mustProject(t *testing.T) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	return project
}

func strictGateInput() gateinput.Input {
	return gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype:  "code_quality",
				Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance},
			},
		},
	}
}

func mustCommand(t *testing.T, projectID string, input gateinput.Input) adoptinitialgate.Command {
	t.Helper()
	cmd, err := adoptinitialgate.NewCommand(testTenant.String(), projectID, input)
	require.NoError(t, err)
	return cmd
}

func TestHandlerSetsTheGateOfAProjectWithNone(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := adoptinitialgate.NewHandler(projects)

	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))

	require.NoError(t, err)
	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Len(t, persisted.GatePolicy().Rules(), 1)
	require.NotEmpty(t, result.Events)
	assert.Equal(t, projectagg.EventNameQualityGateUpdated, result.Events[len(result.Events)-1].Name)
}

func TestHandlerRefusesAProjectThatAlreadyHasRules(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := adoptinitialgate.NewHandler(projects)
	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.NoError(t, err)
	other := gateinput.Input{Rules: []gateinput.RuleInput{{
		Subtype:  "sast",
		Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance},
	}}}

	_, err = handler.Execute(context.Background(), mustCommand(t, project.ID().String(), other))

	require.ErrorIs(t, err, projectagg.ErrGateAlreadySet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	persisted, findErr := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, findErr)
	require.Len(t, persisted.GatePolicy().Rules(), 1)
	assert.Equal(t, "code_quality", persisted.GatePolicy().Rules()[0].Subtype())
}

func TestHandlerReportsAnUnknownProject(t *testing.T) {
	handler := adoptinitialgate.NewHandler(newFakeProjectRepo())

	_, err := handler.Execute(context.Background(), mustCommand(t, "11111111-1111-1111-1111-111111111111", strictGateInput()))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestHandlerPropagatesASaveFailure(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	projects.saveErr = errors.New("disk full")
	handler := adoptinitialgate.NewHandler(projects)

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))

	require.ErrorIs(t, err, projects.saveErr)
}

func TestNewCommandRejectsAGateTheInputCannotBuild(t *testing.T) {
	broken := gateinput.Input{Rules: []gateinput.RuleInput{{
		Subtype:  "coverage",
		Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage},
	}}}

	_, err := adoptinitialgate.NewCommand(testTenant.String(), "proj-1", broken)

	require.ErrorIs(t, err, adoptinitialgate.ErrInvalidCommand)
}

func TestNewCommandRejectsBlankIdentifiers(t *testing.T) {
	_, err := adoptinitialgate.NewCommand("", "proj-1", gateinput.Input{})
	require.ErrorIs(t, err, adoptinitialgate.ErrInvalidCommand)

	_, err = adoptinitialgate.NewCommand(testTenant.String(), " ", gateinput.Input{})
	require.ErrorIs(t, err, adoptinitialgate.ErrInvalidCommand)
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { adoptinitialgate.NewHandler(nil) })
}

func TestHandlerRefusesAProjectWhoseGateWasEmptiedOnPurpose(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projecttest.EnforceGate(t, &project, gatepolicy.Policy{}, projecttest.Moment)
	projects.seed(project)

	_, err := adoptinitialgate.NewHandler(projects).Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))

	require.ErrorIs(t, err, projectagg.ErrGateAlreadySet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	persisted, findErr := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, findErr)
	assert.Empty(t, persisted.GatePolicy().Rules())
}

func TestHandlerExecuteByTheKeyOfTheProject(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	cmd, err := adoptinitialgate.NewCommandByKey(testTenant.String(), "svc", strictGateInput())
	require.NoError(t, err)

	_, err = adoptinitialgate.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Len(t, persisted.GatePolicy().Rules(), 1)
}

func TestHandlerExecuteByAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	projects := newFakeProjectRepo()
	projects.seed(mustProject(t))
	cmd, err := adoptinitialgate.NewCommandByKey(testTenant.String(), "other", strictGateInput())
	require.NoError(t, err)

	_, err = adoptinitialgate.NewHandler(projects).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesWhatCannotBeAKeyAsAProjectThatDoesNotExist(t *testing.T) {
	_, err := adoptinitialgate.NewCommandByKey(testTenant.String(), "Not A Key", strictGateInput())

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesABlankKey(t *testing.T) {
	_, err := adoptinitialgate.NewCommandByKey(testTenant.String(), " ", strictGateInput())

	require.ErrorIs(t, err, adoptinitialgate.ErrInvalidCommand)
}
