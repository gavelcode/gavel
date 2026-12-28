package create_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func zeroToleranceGate() gateinput.Input {
	return gateinput.Input{Rules: []gateinput.RuleInput{
		{Subtype: "code_quality", Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance}},
	}}
}

func TestHandlerExecuteBornWithLanguagesAndGateIsOneSave(t *testing.T) {
	projects := newFakeProjectRepo()
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service",
		create.WithTargetPattern("//backend/..."),
		create.WithLanguages([]string{"Go", "java", "go"}),
		create.WithGate(zeroToleranceGate()),
	)
	require.NoError(t, err)

	result, err := create.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	stored := projects.only(t)
	languages := stored.Languages()
	require.Len(t, languages, 2)
	assert.Equal(t, "go", languages[0].String())
	assert.Equal(t, "java", languages[1].String())
	require.Len(t, stored.GatePolicy().Rules(), 1)
	assert.Equal(t, "code_quality", stored.GatePolicy().Rules()[0].Subtype())
	names := make([]string, 0, len(result.Events))
	for _, announced := range result.Events {
		names = append(names, announced.Name)
	}
	assert.Equal(t, []string{"project.registered", "project.languages_updated", "project.quality_gate_updated"}, names)
	assert.True(t, stored.GateDecided(), "a gate it was born with is its first one")
}

func TestHandlerExecuteWithAnEmptyGateLeavesTheGateUndecided(t *testing.T) {
	projects := newFakeProjectRepo()
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithGate(gateinput.Input{Rules: []gateinput.RuleInput{}}))
	require.NoError(t, err)

	_, err = create.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.False(t, projects.only(t).GateDecided(), "a file without rules has not decided anything")
}

func TestHandlerExecuteWithoutLanguagesNorGateLeavesThemEmpty(t *testing.T) {
	projects := newFakeProjectRepo()
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service")
	require.NoError(t, err)

	_, err = create.NewHandler(projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	stored := projects.only(t)
	assert.Empty(t, stored.Languages())
	assert.Empty(t, stored.GatePolicy().Rules())
}

func TestNewCommandRejectsALanguageTheProjectCannotHold(t *testing.T) {
	_, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithLanguages([]string{"go", "  "}))

	require.Error(t, err)
	require.ErrorIs(t, err, create.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "languages[1]")
}

func TestNewCommandRejectsAGateTheProjectCannotHold(t *testing.T) {
	gate := gateinput.Input{Rules: []gateinput.RuleInput{
		{Subtype: "code_quality", Strategy: gateinput.StrategyInput{Type: "nonsense"}},
	}}

	_, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithGate(gate))

	require.Error(t, err)
	require.ErrorIs(t, err, create.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "quality gate")
}

func TestPreviewDescribesTheProjectThatWouldBeBorn(t *testing.T) {
	minDelta := 2.5
	gate := gateinput.Input{Rules: []gateinput.RuleInput{
		{
			Subtype:  "coverage",
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: projecttest.Number(80)}},
			MinDelta: &minDelta,
		},
	}}
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service",
		create.WithLanguages([]string{"Go"}),
		create.WithGate(gate),
	)
	require.NoError(t, err)

	preview, err := create.Preview(cmd)

	require.NoError(t, err)
	assert.Equal(t, "backend", preview.Key)
	assert.Equal(t, "main", preview.DefaultBranch)
	assert.Equal(t, []string{"go"}, preview.Languages)
	require.Len(t, preview.GateRules, 1)
	assert.Equal(t, "coverage", preview.GateRules[0].Subtype)
	assert.Equal(t, gateinput.StrategyTypeMinPercentage, preview.GateRules[0].Strategy)
	assert.InDelta(t, 80.0, preview.GateRules[0].Thresholds["min"], 0)
	require.NotNil(t, preview.GateRules[0].MinDelta)
	assert.InDelta(t, 2.5, *preview.GateRules[0].MinDelta, 0)
}

func TestPreviewKeepsTheRequestedDefaultBranch(t *testing.T) {
	cmd, err := create.NewCommand(testTenant.String(), "backend", "Backend Service", create.WithDefaultBranch("develop"))
	require.NoError(t, err)

	preview, err := create.Preview(cmd)

	require.NoError(t, err)
	assert.Equal(t, "develop", preview.DefaultBranch)
}

func TestPreviewRefusesWhatExecuteWouldRefuse(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		project string
		options []create.Option
	}{
		{name: "key", key: "UPPER_CASE", project: "Backend"},
		{name: "branch", key: "backend", project: "Backend", options: []create.Option{create.WithDefaultBranch("bad..name")}},
		{name: "pattern", key: "backend", project: "Backend", options: []create.Option{create.WithTargetPattern("backend")}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := create.NewCommand(testTenant.String(), testCase.key, testCase.project, testCase.options...)
			require.NoError(t, err)

			_, previewErr := create.Preview(cmd)
			_, executeErr := create.NewHandler(newFakeProjectRepo()).Execute(context.Background(), cmd)

			require.Error(t, previewErr)
			assert.Equal(t, failure.Validation, failure.Of(previewErr))
			require.Error(t, executeErr)
			assert.Equal(t, executeErr.Error(), previewErr.Error())
		})
	}
}
