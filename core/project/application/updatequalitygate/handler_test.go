package updatequalitygate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestHandlerExecuteSuccessful(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)
	cmd := mustCommand(t, project.ID().String(), strictGateInput())

	_, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, len(persisted.GatePolicy().Rules()), "quality gate updated and saved")
}

func TestHandlerExecuteProjectThatDoesNotExist(t *testing.T) {
	projects := newFakeProjectRepo()

	handler := updatequalitygate.NewHandler(projects)
	cmd := mustCommand(t, uuid.NewString(), gateinput.Input{})

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteProjectNotFound(t *testing.T) {
	projects := newFakeProjectRepo()

	handler := updatequalitygate.NewHandler(projects)
	cmd, err := updatequalitygate.NewCommand(testTenant.String(), "11111111-1111-1111-1111-111111111111", gateinput.Input{})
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

	handler := updatequalitygate.NewHandler(projects)

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.Error(t, err)
}

func TestHandlerExecuteEmptyQualityGateAccepted(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)
	cmd := mustCommand(t, project.ID().String(), gateinput.Input{})

	_, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err, "empty quality gate is a valid configuration (no rules)")
}

func TestHandlerExecuteDrainsEvent(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)
	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.NoError(t, err)

	require.NotEmpty(t, result.Events, "QualityGateUpdated event drained to caller")
	assert.Equal(t, projectagg.EventNameQualityGateUpdated, result.Events[len(result.Events)-1].Name)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Empty(t, persisted.Events(), "events drained before persistence; not retained")
}

func TestHandlerExecuteReportsEventsOnDiff(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)
	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.NoError(t, err)
	assert.NotEmpty(t, result.Events)
}

func TestHandlerExecuteReportsNoEventsWhenEqual(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.NoError(t, err)
	assert.Empty(t, result.Events)
	assert.Empty(t, result.Events, "no events emitted for no-op update")
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { updatequalitygate.NewHandler(nil) })
}

func mustCommand(t *testing.T, projectID string, input gateinput.Input) updatequalitygate.Command {
	t.Helper()
	cmd, err := updatequalitygate.NewCommand(testTenant.String(), projectID, input)
	require.NoError(t, err)
	return cmd
}

func mustProject(t *testing.T) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func TestHandlerExecuteMaxViolationsStrategy(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)
	input := gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype: "architecture",
				Strategy: gateinput.StrategyInput{
					Type:          gateinput.StrategyTypeMaxViolations,
					MaxViolations: &gateinput.MaxViolations{Max: projecttest.Count(5)},
				},
			},
		},
	}

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), input))
	require.NoError(t, err)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, len(persisted.GatePolicy().Rules()))
}

func TestHandlerExecuteMinNewCodeCoverageStrategy(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)

	handler := updatequalitygate.NewHandler(projects)
	input := gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype: "new_code_coverage",
				Strategy: gateinput.StrategyInput{
					Type:               gateinput.StrategyTypeMinNewCodeCoverage,
					MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{Min: projecttest.Number(80)},
				},
			},
		},
	}

	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), input))
	require.NoError(t, err)

	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, len(persisted.GatePolicy().Rules()))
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

func TestHandlerExecuteByTheKeyOfTheProject(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	cmd, err := updatequalitygate.NewCommandByKey(testTenant.String(), "svc", strictGateInput())
	require.NoError(t, err)

	_, err = updatequalitygate.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	persisted, err := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	assert.Len(t, persisted.GatePolicy().Rules(), 1)
}

func TestHandlerExecuteByAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	projects := newFakeProjectRepo()
	projects.seed(mustProject(t))
	cmd, err := updatequalitygate.NewCommandByKey(testTenant.String(), "other", strictGateInput())
	require.NoError(t, err)

	_, err = updatequalitygate.NewHandler(projects).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesWhatCannotBeAKeyAsAProjectThatDoesNotExist(t *testing.T) {
	_, err := updatequalitygate.NewCommandByKey(testTenant.String(), "Not A Key", strictGateInput())

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesABlankKey(t *testing.T) {
	_, err := updatequalitygate.NewCommandByKey(testTenant.String(), " ", strictGateInput())

	require.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)
}
