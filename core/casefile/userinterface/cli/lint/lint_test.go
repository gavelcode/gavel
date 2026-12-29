package lint_test

import (
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/lint"
)

type recordingRunner struct {
	calls []judge.RunOptions
	err   error
}

func (r *recordingRunner) Run(_ *cobra.Command, opts judge.RunOptions) error {
	r.calls = append(r.calls, opts)
	return r.err
}

func execute(t *testing.T, runner *recordingRunner, args ...string) error {
	t.Helper()
	cmd := lint.NewCommand(runner)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return fmt.Errorf("execute gavel lint: %w", err)
	}
	return nil
}

func TestNewCommand_IsNamedLint(t *testing.T) {
	cmd := lint.NewCommand(&recordingRunner{})

	assert.Equal(t, "lint", cmd.Use)
	assert.NotNil(t, cmd.RunE)
}

func TestNewCommand_RunsTheJudgePipelineInQuickMode(t *testing.T) {
	runner := &recordingRunner{}

	require.NoError(t, execute(t, runner))

	require.Len(t, runner.calls, 1)
	assert.True(t, runner.calls[0].Quick)
}

func TestNewCommand_AcceptsTargetFile(t *testing.T) {
	runner := &recordingRunner{}

	require.NoError(t, execute(t, runner, "--target-file=core/a.go"))

	require.Len(t, runner.calls, 1)
	assert.Equal(t, "core/a.go", runner.calls[0].TargetFile)
}

func TestNewCommand_RejectsRemovedScopingFlags(t *testing.T) {
	for _, args := range [][]string{{"--affected"}, {"--base-ref", "main"}} {
		t.Run(args[0], func(t *testing.T) {
			runner := &recordingRunner{}

			err := execute(t, runner, args...)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "unknown flag: "+args[0])
			assert.Empty(t, runner.calls)
		})
	}
}

func TestNewCommand_RegistersNoAffectedFlags(t *testing.T) {
	cmd := lint.NewCommand(&recordingRunner{})

	assert.Nil(t, cmd.Flags().Lookup("affected"))
	assert.Nil(t, cmd.Flags().Lookup("base-ref"))
}

func TestNewCommand_ForwardsTheSharedFlags(t *testing.T) {
	runner := &recordingRunner{}

	require.NoError(t, execute(t, runner,
		"--config=cfg.yaml", "--commit=abc", "--branch=feat", "--json", "--timeout=5m",
		"--project=core", "--summary", "--absolute", "--no-baseline-update",
		"--server=https://gavel.example.com", "--token=secret",
		"--output-sarif=out.sarif",
	))

	require.Len(t, runner.calls, 1)
	got := runner.calls[0]
	assert.Equal(t, "cfg.yaml", got.Config)
	assert.Equal(t, "abc", got.CommitSHA)
	assert.Equal(t, "feat", got.Branch)
	assert.True(t, got.JSONOutput)
	assert.Equal(t, 5*time.Minute, got.Timeout)
	assert.Equal(t, "core", got.Project)
	assert.True(t, got.Summary)
	assert.True(t, got.Absolute)
	assert.True(t, got.NoBaselineUpdate)
	assert.Equal(t, "https://gavel.example.com", got.ServerURL)
	assert.Equal(t, "secret", got.ServerToken)
	assert.Equal(t, "out.sarif", got.OutputSARIF)
}

func TestNewCommand_HasNoGavelspaceFlag(t *testing.T) {
	cmd := lint.NewCommand(&recordingRunner{})

	assert.Nil(t, cmd.Flags().Lookup("gavelspace"))
}

func TestNewCommand_HasNoQuickFlag(t *testing.T) {
	cmd := lint.NewCommand(&recordingRunner{})

	assert.Nil(t, cmd.Flags().Lookup("quick"))
}

func TestNewCommand_PropagatesRunnerError(t *testing.T) {
	runner := &recordingRunner{err: judge.ErrVerdictFail}

	err := execute(t, runner)

	require.ErrorIs(t, err, judge.ErrVerdictFail)
}

func TestNewCommand_DoesNotExposeSubmissionFlags(t *testing.T) {
	cmd := lint.NewCommand(&recordingRunner{})

	for _, name := range []string{"require-submit", "pr-number", "pr-title", "pr-author", "pr-branch"} {
		assert.Nil(t, cmd.Flags().Lookup(name), name)
	}
	assert.NotNil(t, cmd.Flags().Lookup("server"))
	assert.NotNil(t, cmd.Flags().Lookup("token"))
}

func TestNewCommand_DoesNotExposeOutputLCOV(t *testing.T) {
	cmd := lint.NewCommand(&recordingRunner{})

	assert.Nil(t, cmd.Flags().Lookup("output-lcov"))
}
