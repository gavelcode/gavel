package judge_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

type recordingVerdicts struct {
	forgotten [][]string
	left      [][]storedverdicts.Unfinished
	leaveErr  error
}

func (r *recordingVerdicts) Forget(_ context.Context, _ string, projects []string) error {
	r.forgotten = append(r.forgotten, projects)
	return nil
}

func (r *recordingVerdicts) Leave(_ context.Context, _ string, runs []storedverdicts.Unfinished) error {
	r.left = append(r.left, runs)
	return r.leaveErr
}

func (r *recordingVerdicts) Finish(context.Context, string, []storedverdicts.Unfinished) error {
	return nil
}

func (r *recordingVerdicts) Unfinished(context.Context, string) ([]storedverdicts.Unfinished, error) {
	return nil, nil
}

func (r *recordingVerdicts) Save(context.Context, string, []storedverdicts.Verdict) error { return nil }

func (r *recordingVerdicts) Load(context.Context, string) (storedverdicts.Loaded, error) {
	return storedverdicts.Loaded{}, nil
}

type markingRun struct {
	verdicts  *recordingVerdicts
	workspace string
	command   *cobra.Command
	output    bytes.Buffer
}

func aJudgeThatMarks(t *testing.T, quick bool) *markingRun {
	t.Helper()
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}
	dependencies := newRunDeps(t, finder)
	scene := &markingRun{verdicts: &recordingVerdicts{}, workspace: t.TempDir()}
	writeGavelConfig(t, scene.workspace)
	dependencies.verdicts = scene.verdicts
	dependencies.resolveWorkspace = func() (string, error) { return scene.workspace, nil }
	if quick {
		scene.command = newQuickCommand(dependencies)
	} else {
		scene.command = judge.NewCommand(runnerOf(dependencies))
		scene.command.Args = cobra.NoArgs
		runnerOf(dependencies).MarkWhenRefused(scene.command)
	}
	scene.command.SetOut(&scene.output)
	scene.command.SetErr(&scene.output)
	return scene
}

func (scene *markingRun) run(args ...string) error {
	scene.command.SetArgs(args)
	if err := scene.command.Execute(); err != nil {
		return fmt.Errorf("run the command: %w", err)
	}
	return nil
}

func withoutTime(runs [][]storedverdicts.Unfinished) [][]storedverdicts.Unfinished {
	plain := make([][]storedverdicts.Unfinished, 0, len(runs))
	for _, each := range runs {
		copied := make([]storedverdicts.Unfinished, 0, len(each))
		for _, run := range each {
			run.StartedAt = time.Time{}
			copied = append(copied, run)
		}
		plain = append(plain, copied)
	}
	return plain
}

func TestRun_AnOptionThatIsRefusedHasLeftTheMarkAndForgottenTheVerdictsOfTheProjectsFirst(t *testing.T) {
	for _, refused := range []string{"--timeout=0", "--timeout=-1s", "--commit=", "--branch=", "--config=", "--project=", "--server=", "--token=", "--output-sarif=", "--output-lcov=", "--pr-title=", "--pr-number=0", "--pr-number=7", "--pr-author=someone"} {
		t.Run(refused, func(t *testing.T) {
			scene := aJudgeThatMarks(t, false)

			err := scene.run(refused)

			require.Error(t, err)
			assert.Equal(t, [][]storedverdicts.Unfinished{{{Project: "core"}}}, withoutTime(scene.verdicts.left))
			assert.Equal(t, [][]string{{"core"}}, scene.verdicts.forgotten)
		})
	}
}

func TestRun_AFlagOrAWordThatCobraRefusesHasLeftTheMarkOfAnUnknownScope(t *testing.T) {
	for _, refused := range [][]string{{"--no-such-flag"}, {"--timeout=banana"}, {"--pr-number=many"}, {"--project=core", "--no-such-flag"}, {"extra"}} {
		t.Run(refused[len(refused)-1], func(t *testing.T) {
			scene := aJudgeThatMarks(t, false)

			err := scene.run(refused...)

			require.Error(t, err)
			assert.Equal(t, [][]storedverdicts.Unfinished{{{Full: true}}}, withoutTime(scene.verdicts.left))
			assert.Empty(t, scene.verdicts.forgotten, "nothing is deleted that the run was not sure to judge")
		})
	}
}

func TestRun_AProjectOfGavelYamlIsMarkedAndForgottenWhenTheRunIsRefused(t *testing.T) {
	scene := aJudgeThatMarks(t, false)

	err := scene.run("--project=core", "--commit=")

	require.Error(t, err)
	assert.Equal(t, [][]storedverdicts.Unfinished{{{Project: "core"}}}, withoutTime(scene.verdicts.left))
	assert.Equal(t, [][]string{{"core"}}, scene.verdicts.forgotten)
}

func TestRun_AProjectThatIsNotInGavelYamlLeavesAMarkOfAnUnknownScopeAndDeletesNothing(t *testing.T) {
	scene := aJudgeThatMarks(t, false)

	err := scene.run("--project=nowhere", "--timeout=0")

	require.Error(t, err)
	assert.Equal(t, [][]storedverdicts.Unfinished{{{}}}, withoutTime(scene.verdicts.left))
	assert.Empty(t, scene.verdicts.forgotten)
}

func TestRun_ARunThatStoresNothingLeavesNoMarkEvenWhenItIsRefused(t *testing.T) {
	t.Run("dry run", func(t *testing.T) {
		scene := aJudgeThatMarks(t, false)

		require.Error(t, scene.run("--dry-run", "--timeout=0"))
		require.Error(t, scene.run("--dry-run", "--commit="))
		require.Error(t, scene.run("--dry-run", "--no-such-flag"))

		assert.Empty(t, scene.verdicts.left)
		assert.Empty(t, scene.verdicts.forgotten)
	})
	t.Run("lint", func(t *testing.T) {
		scene := aJudgeThatMarks(t, true)

		require.Error(t, scene.run("--timeout=0"))
		require.Error(t, scene.run("--commit="))
		require.Error(t, scene.run("--target-file=core/a.go", "--commit="))

		assert.Empty(t, scene.verdicts.left)
		assert.Empty(t, scene.verdicts.forgotten)
	})
}

func TestRun_AMarkThatCannotBeLeftStopsTheRunAndSaysSo(t *testing.T) {
	scene := aJudgeThatMarks(t, false)
	scene.verdicts.leaveErr = errors.New("permission denied")

	good := scene.run()
	refused := scene.run("--no-such-flag")

	require.Error(t, good)
	assert.Contains(t, good.Error(), "mark the run as not finished: permission denied")
	assert.NotContains(t, scene.output.String(), "PASS")
	require.Error(t, refused)
	assert.Contains(t, refused.Error(), "unknown flag: --no-such-flag")
	assert.Contains(t, refused.Error(), "mark the run as not finished: permission denied")
}

func TestRun_AWorkspaceThatIsNotFoundLeavesNoMarkAndSaysSo(t *testing.T) {
	scene := aJudgeThatMarks(t, false)
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	dependencies.verdicts = scene.verdicts
	dependencies.resolveWorkspace = func() (string, error) { return "", errors.New("no workspace here") }
	command := judge.NewCommand(runnerOf(dependencies))
	command.SetArgs([]string{"--timeout=0"})
	command.SetOut(&scene.output)
	command.SetErr(&scene.output)

	err := command.Execute()

	require.EqualError(t, err, "no workspace here")
	assert.Empty(t, scene.verdicts.left)
}
