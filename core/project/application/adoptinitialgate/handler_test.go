package adoptinitialgate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func mustProject(t *testing.T) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."))
	require.NoError(t, err)
	return project
}

func strictGateInput() updatequalitygate.Input {
	return updatequalitygate.Input{
		Rules: []updatequalitygate.RuleInput{
			{
				Subtype:  "code_quality",
				Strategy: updatequalitygate.StrategyInput{Type: updatequalitygate.StrategyTypeZeroTolerance},
			},
		},
	}
}

func mustCommand(t *testing.T, projectID string, input updatequalitygate.Input) adoptinitialgate.Command {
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
	assert.Equal(t, aggregates.EventNameQualityGateUpdated, result.Events[len(result.Events)-1].Name)
}

func TestHandlerRefusesAProjectThatAlreadyHasRules(t *testing.T) {
	projects := newFakeProjectRepo()
	project := mustProject(t)
	projects.seed(project)
	handler := adoptinitialgate.NewHandler(projects)
	_, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), strictGateInput()))
	require.NoError(t, err)
	other := updatequalitygate.Input{Rules: []updatequalitygate.RuleInput{{
		Subtype:  "sast",
		Strategy: updatequalitygate.StrategyInput{Type: updatequalitygate.StrategyTypeZeroTolerance},
	}}}

	_, err = handler.Execute(context.Background(), mustCommand(t, project.ID().String(), other))

	require.ErrorIs(t, err, aggregates.ErrGateAlreadySet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	persisted, findErr := projects.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, findErr)
	require.Len(t, persisted.GatePolicy().Rules(), 1)
	assert.Equal(t, "code_quality", persisted.GatePolicy().Rules()[0].Subtype())
}

func TestHandlerReportsAnUnknownProject(t *testing.T) {
	handler := adoptinitialgate.NewHandler(newFakeProjectRepo())

	_, err := handler.Execute(context.Background(), mustCommand(t, "11111111-1111-1111-1111-111111111111", strictGateInput()))

	require.Error(t, err)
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

func TestNewCommandReusesTheGateInputValidation(t *testing.T) {
	broken := updatequalitygate.Input{Rules: []updatequalitygate.RuleInput{{
		Subtype:  "coverage",
		Strategy: updatequalitygate.StrategyInput{Type: updatequalitygate.StrategyTypeMinPercentage},
	}}}

	_, err := adoptinitialgate.NewCommand(testTenant.String(), "proj-1", broken)

	require.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)
}

func TestNewCommandRejectsBlankIdentifiers(t *testing.T) {
	_, err := adoptinitialgate.NewCommand("", "proj-1", updatequalitygate.Input{})
	require.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)

	_, err = adoptinitialgate.NewCommand(testTenant.String(), " ", updatequalitygate.Input{})
	require.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { adoptinitialgate.NewHandler(nil) })
}
