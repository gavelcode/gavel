package lint_test

import (
	"io"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/userinterface/cli/lint"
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
	return cmd.Execute()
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

func TestNewCommand_AcceptsTheLintOnlyScopingFlags(t *testing.T) {
	runner := &recordingRunner{}

	require.NoError(t, execute(t, runner, "--affected", "--base-ref=origin/main", "--target-file=core/a.go"))

	require.Len(t, runner.calls, 1)
	assert.True(t, runner.calls[0].Affected)
	assert.Equal(t, "origin/main", runner.calls[0].BaseRef)
	assert.Equal(t, "core/a.go", runner.calls[0].TargetFile)
}

func TestNewCommand_ForwardsTheSharedFlags(t *testing.T) {
	runner := &recordingRunner{}

	require.NoError(t, execute(t, runner,
		"--config=cfg.yaml", "--commit=abc", "--branch=feat", "--json", "--timeout=5m",
		"--project=core", "--summary", "--absolute", "--no-baseline-update",
		"--server=https://gavel.example.com", "--token=secret", "--require-submit",
		"--pr-number=7", "--pr-title=title", "--pr-author=me", "--pr-branch=feat",
		"--output-sarif=out.sarif", "--gavelspace=space",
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
	assert.True(t, got.RequireSubmit)
	assert.Equal(t, 7, got.PRNumber)
	assert.Equal(t, "title", got.PRTitle)
	assert.Equal(t, "me", got.PRAuthor)
	assert.Equal(t, "feat", got.PRBranch)
	assert.Equal(t, "out.sarif", got.OutputSARIF)
	assert.Equal(t, "space", got.Gavelspace)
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
