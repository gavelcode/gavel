package executor_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func TestRun_EchoCommand(t *testing.T) {
	cli := executor.NewWithBinary("echo", "")

	out, err := cli.Run(context.Background(), "hello")

	require.NoError(t, err)
	assert.Equal(t, 0, out.ExitCode)
	assert.Equal(t, "hello\n", out.Stdout)
	assert.Empty(t, out.Stderr)
}

func TestRun_FailingCommandEndsByItself(t *testing.T) {
	cli := executor.NewWithBinary("false", "")

	out, err := cli.Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 1, out.ExitCode)
}

func TestRun_KeepsStdoutAndStderrApart(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	out, err := cli.Run(context.Background(), "-c", "echo said-out; echo said-err >&2; exit 3")

	require.NoError(t, err)
	assert.Equal(t, 3, out.ExitCode)
	assert.Equal(t, "said-out\n", out.Stdout)
	assert.Equal(t, "said-err\n", out.Stderr)
}

func TestRun_NonexistentBinaryIsAnErrorThatSaysSo(t *testing.T) {
	cli := executor.NewWithBinary("nonexistent-binary-xyz", "")

	_, err := cli.Run(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not start")
	assert.Contains(t, err.Error(), "nonexistent-binary-xyz")
}

func TestRun_KilledBySignalIsAnErrorThatSaysSo(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	_, err := cli.Run(context.Background(), "-c", "echo before-it-died >&2; kill -9 $$")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "killed")
	assert.Contains(t, err.Error(), "before-it-died")
}

func TestRun_TimeoutIsAnErrorThatSaysSo(t *testing.T) {
	cli := executor.NewWithBinary("sleep", "").WithTimeout(100 * time.Millisecond)

	_, err := cli.Run(context.Background(), "5")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not finish in 100ms")
}

func TestRun_CancelledIsAnErrorThatSaysSo(t *testing.T) {
	cli := executor.NewWithBinary("sleep", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := cli.Run(ctx, "5")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "cancelled")
}

func TestRunJSON_AppendsFlag(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	out, err := cli.RunJSON(context.Background(), "-c", `echo "{\"args\":\"$*\"}"`, "judge")

	require.NoError(t, err)
	assert.JSONEq(t, `{"args":"--json"}`, out.Stdout)
}

func TestRunJSON_DocumentWithFailingExitIsAnswered(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	out, err := cli.RunJSON(context.Background(), "-c", `echo '{"verdict":"fail"}'; exit 1`)

	require.NoError(t, err)
	assert.Equal(t, 1, out.ExitCode)
	assert.JSONEq(t, `{"verdict":"fail"}`, out.Stdout)
}

func TestRunJSON_AnythingBeforeTheDocumentIsNotAJSONDocument(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	_, err := cli.RunJSON(context.Background(), "-c", `echo 'warning: server unreachable'; echo '{"projects":[]}'`)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "warning: server unreachable")
	assert.NotContains(t, err.Error(), "invalid character")
}

func TestRunJSON_NotJSONSaysWhatTheCommandSaidInStderr(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	_, err := cli.RunJSON(context.Background(), "-c", "echo 'half-printed'; echo 'gavel.yaml not found; run gavel init' >&2; exit 1")

	require.Error(t, err)
	assert.Equal(t, "gavel.yaml not found; run gavel init", err.Error())
}

func TestRunJSON_NotJSONWithoutStderrSaysStdout(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	_, err := cli.RunJSON(context.Background(), "-c", "echo 'plain words'")

	require.Error(t, err)
	assert.Equal(t, "plain words", err.Error())
}

func TestRunJSON_SayingNothingIsStillAnError(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	_, err := cli.RunJSON(context.Background(), "-c", "exit 2")

	require.Error(t, err)
	assert.NotEmpty(t, strings.TrimSpace(err.Error()))
	assert.Contains(t, err.Error(), "exit status 2")
}

func TestRunDocument_DoesNotAddTheFlagAndDemandsJSON(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	out, err := cli.RunDocument(context.Background(), "-c", `echo "{\"args\":$#}"`)
	require.NoError(t, err)
	assert.JSONEq(t, `{"args":0}`, out.Stdout)

	_, err = cli.RunDocument(context.Background(), "-c", "echo 'not a document' >&2; exit 1")
	require.Error(t, err)
	assert.Equal(t, "not a document", err.Error())
}

func TestRunIn_UsesProvidedGavelspace(t *testing.T) {
	cli := executor.NewWithBinary("pwd", "/tmp")

	out, err := cli.RunIn(context.Background(), "/")

	require.NoError(t, err)
	assert.Equal(t, "/", strings.TrimSpace(out.Stdout))
}

func TestRunIn_FallsBackToDefaultWorkspace(t *testing.T) {
	cli := executor.NewWithBinary("pwd", "/tmp")

	out, err := cli.RunIn(context.Background(), "")

	require.NoError(t, err)
	assert.Contains(t, strings.TrimSpace(out.Stdout), "/tmp")
}

func TestRunInJSON_AppendsFlag(t *testing.T) {
	cli := executor.NewWithBinary("bash", "")

	out, err := cli.RunInJSON(context.Background(), "", "-c", `echo "[\"$*\"]"`, "judge")

	require.NoError(t, err)
	assert.JSONEq(t, `["--json"]`, out.Stdout)
}

func TestNew_ReturnsNonNil(t *testing.T) {
	cli := executor.New("/tmp")
	require.NotNil(t, cli)
}

func TestAnswer_ErrorIsAnErrorResultWithItsReason(t *testing.T) {
	result := executor.Answer("", errors.New("gavel.yaml not found"))

	assert.True(t, result.IsError)
	assert.Equal(t, "gavel.yaml not found", textOf(t, result))
}

func TestAnswer_TextIsTheResult(t *testing.T) {
	result := executor.Answer("all good", nil)

	assert.False(t, result.IsError)
	assert.Equal(t, "all good", textOf(t, result))
}

func TestAnswer_ErrorWithoutWordsStillSaysSomething(t *testing.T) {
	result := executor.Answer("", errors.New(""))

	assert.True(t, result.IsError)
	assert.NotEmpty(t, textOf(t, result))
}

func TestRunIn_TheChildDoesNotInheritAnotherWorkspace(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	other := t.TempDir()
	given := t.TempDir()
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", other)
	t.Setenv("GAVEL_EXECUTOR_TEST_CHILD", "1")
	cli := executor.NewWithBinary(self, "")

	out, err := cli.RunIn(context.Background(), given, "-test.run=^TestChildReportsItsWorkspace$")

	require.NoError(t, err)
	resolved, err := filepath.EvalSymlinks(given)
	require.NoError(t, err)
	assert.Contains(t, out.Stdout, "variable=<>")
	assert.Contains(t, out.Stdout, "dir=<"+resolved+">")
}

func TestChildReportsItsWorkspace(t *testing.T) {
	if os.Getenv("GAVEL_EXECUTOR_TEST_CHILD") != "1" {
		t.Skip("runs only as the child of another test")
	}
	dir, err := os.Getwd()
	require.NoError(t, err)
	_, err = fmt.Fprintf(os.Stdout, "variable=<%s> dir=<%s>\n", os.Getenv("BUILD_WORKSPACE_DIRECTORY"), dir)
	require.NoError(t, err)
}

func TestRun_WithoutAWorkspaceTheChildRunsInTheOneBazelRunWasStartedFrom(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	started := t.TempDir()
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", started)
	t.Setenv("GAVEL_EXECUTOR_TEST_CHILD", "1")
	t.Chdir(t.TempDir())
	cli := executor.NewWithBinary(self, "")

	for name, run := range map[string]func() (executor.Outcome, error){
		"run": func() (executor.Outcome, error) {
			return cli.Run(context.Background(), "-test.run=^TestChildReportsItsWorkspace$")
		},
		"run in": func() (executor.Outcome, error) {
			return cli.RunIn(context.Background(), "", "-test.run=^TestChildReportsItsWorkspace$")
		},
	} {
		out, err := run()

		require.NoError(t, err, name)
		resolved, err := filepath.EvalSymlinks(started)
		require.NoError(t, err)
		assert.Contains(t, out.Stdout, "variable=<>", name)
		assert.Contains(t, out.Stdout, "dir=<"+resolved+">", name)
	}
}

func TestRun_AWorkspaceGivenWinsOverTheOneBazelRunWasStartedFrom(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	given := t.TempDir()
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", t.TempDir())
	t.Setenv("GAVEL_EXECUTOR_TEST_CHILD", "1")
	cli := executor.NewWithBinary(self, given)

	out, err := cli.Run(context.Background(), "-test.run=^TestChildReportsItsWorkspace$")

	require.NoError(t, err)
	resolved, err := filepath.EvalSymlinks(given)
	require.NoError(t, err)
	assert.Contains(t, out.Stdout, "dir=<"+resolved+">")
}
