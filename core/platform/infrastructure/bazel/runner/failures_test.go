package runner_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func failureStream(t *testing.T, events ...map[string]any) func(string, []string) {
	t.Helper()
	return func(_ string, args []string) {
		var bepPath string
		for _, arg := range args {
			if value, ok := strings.CutPrefix(arg, "--build_event_json_file="); ok {
				bepPath = value
			}
		}
		require.NotEmpty(t, bepPath)
		lines := make([]string, 0, len(events))
		for _, event := range events {
			lines = append(lines, mustJSON(t, event))
		}
		require.NoError(t, os.WriteFile(bepPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	}
}

func failedAction(label, stderrURI string) map[string]any {
	return map[string]any{
		"id":     map[string]any{"actionCompleted": map[string]any{"label": label, "primaryOutput": "bazel-out/x.a"}},
		"action": map[string]any{"exitCode": 1, "label": label, "stderr": map[string]any{"name": "stderr", "uri": stderrURI}},
	}
}

func TestRunAnalysis_ABuildThatFailedNamesTheTargetAndTheFirstErrorsOfTheCompiler(t *testing.T) {
	dir := t.TempDir()
	stderr := filepath.Join(dir, "stderr-1")
	require.NoError(t, os.WriteFile(stderr, []byte("internal/domain/customer/broken.go:3:14: syntax error: unexpected {, expected )\ncompilepkg: error running subcommand: exit status 2\n"), 0o600))
	fake := &fakeRunner{
		results: []fakeResult{{Stderr: []byte("noise"), Err: exitStatusError{bazelExitBuildFailed}}},
		runHook: failureStream(t, failedAction("//internal/domain/customer:customer", "file://"+stderr)),
	}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), analysisConfig("//internal/..."))

	require.NoError(t, err, "a build that failed is a result that says what failed")
	var failed runner.BuildFailedError
	require.ErrorAs(t, result.BuildWarning, &failed)
	require.Len(t, failed.Targets, 1)
	assert.Equal(t, "//internal/domain/customer:customer", failed.Targets[0].Label)
	assert.Equal(t, []string{"internal/domain/customer/broken.go:3:14: syntax error: unexpected {, expected )", "compilepkg: error running subcommand: exit status 2"}, failed.Targets[0].Errors)
	assert.Contains(t, result.BuildWarning.Error(), "//internal/domain/customer:customer")
	assert.Contains(t, result.BuildWarning.Error(), "broken.go:3:14: syntax error")
	assert.NotContains(t, result.BuildWarning.Error(), "exit status 1")
}

func TestRunAnalysis_ABuildFileThatCannotBeReadIsNamedWithItsFileAndLine(t *testing.T) {
	progress := map[string]any{
		"id": map[string]any{"progress": map[string]any{}},
		"progress": map[string]any{"stderr": "Loading: 0 packages loaded\n" +
			"ERROR: /ws/core/BUILD.bazel:14:1: name 'go_librari' is not defined (did you mean 'go_library'?)\n" +
			"ERROR: package contains errors: core\n" +
			"ERROR: /ws/app/BUILD.bazel:3:11: no such target '//core:lib': target 'lib' not declared in package 'core'\n" +
			"ERROR: /ws/core/BUILD.bazel:3:11: GoCompilePkg core/lib.a failed: (Exit 1): builder failed\n"},
	}
	consequence := map[string]any{
		"id":      map[string]any{"targetConfigured": map[string]any{"label": "//app:app"}},
		"aborted": map[string]any{"reason": "ANALYSIS_FAILURE"},
	}
	fake := &fakeRunner{
		results: []fakeResult{{Err: exitStatusError{bazelExitBuildFailed}}},
		runHook: failureStream(t, progress, consequence),
	}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	var failed runner.BuildFailedError
	require.ErrorAs(t, result.BuildWarning, &failed)
	assert.Equal(t, []string{"/ws/core/BUILD.bazel:14:1: name 'go_librari' is not defined (did you mean 'go_library'?)"}, failed.Problems)
	assert.Equal(t, "the build failed: /ws/core/BUILD.bazel:14:1: name 'go_librari' is not defined (did you mean 'go_library'?)", result.BuildWarning.Error())
}

func TestRunAnalysis_ATargetThatFailedInSeveralActionsIsNamedOnce(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "stderr-1")
	second := filepath.Join(dir, "stderr-2")
	require.NoError(t, os.WriteFile(first, []byte("a.go:1:1: first\n"), 0o600))
	require.NoError(t, os.WriteFile(second, []byte("b.go:2:2: second\n"), 0o600))
	fake := &fakeRunner{
		results: []fakeResult{{Err: exitStatusError{bazelExitBuildFailed}}},
		runHook: failureStream(t, failedAction("//a:lib", "file://"+first), failedAction("//a:lib", "file://"+second)),
	}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), analysisConfig("//a/..."))

	require.NoError(t, err)
	var failed runner.BuildFailedError
	require.ErrorAs(t, result.BuildWarning, &failed)
	require.Len(t, failed.Targets, 1)
	assert.Equal(t, []string{"a.go:1:1: first", "b.go:2:2: second"}, failed.Targets[0].Errors)
}

func TestRunAnalysis_ATestThatFailedIsNamed(t *testing.T) {
	fake := &fakeRunner{
		results: []fakeResult{{Err: exitStatusError{bazelExitTestsFailed}}},
		runHook: failureStream(t,
			map[string]any{"id": map[string]any{"testSummary": map[string]any{"label": "//core:b_test"}}, "testSummary": map[string]any{"overallStatus": "FAILED"}},
			map[string]any{"id": map[string]any{"testSummary": map[string]any{"label": "//core:a_test"}}, "testSummary": map[string]any{"overallStatus": "TIMEOUT"}},
			map[string]any{"id": map[string]any{"testSummary": map[string]any{"label": "//core:ok_test"}}, "testSummary": map[string]any{"overallStatus": "PASSED"}},
		),
	}
	config := analysisConfig("//core/...")
	config.IncludeCoverage = true

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Equal(t, []string{"//core:a_test", "//core:b_test"}, result.FailedTests)
}

func TestRunAnalysis_APatternThatMatchesNothingIsAProblemOfTheProject(t *testing.T) {
	fake := &fakeRunner{
		results: []fakeResult{{Stderr: []byte("ERROR: no targets found beneath 'nothing'"), Err: exitStatusError{bazelExitBuildFailed}}},
		runHook: failureStream(t, map[string]any{
			"id":      map[string]any{"pattern": map[string]any{"pattern": []string{"//nothing/..."}}},
			"aborted": map[string]any{"reason": "LOADING_FAILURE", "description": "no targets found beneath 'nothing'"},
		}),
	}

	_, err := runner.NewBazel(fake).RunAnalysis(t.Context(), analysisConfig("//nothing/...", "-//nothing/gen/..."))

	var failed runner.RunFailedError
	require.ErrorAs(t, err, &failed)
	assert.False(t, failed.OfTheWorkspace())
	assert.Equal(t, "no target matches //nothing/...: check the pattern of the project in gavel.yaml", err.Error())
	assert.Contains(t, failed.Detail(), "--aspects")
	assert.NotContains(t, err.Error(), "--aspects")
}

func TestRunAnalysis_WithoutBazelInThePathTheErrorSaysSo(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Err: fmt.Errorf("fork/exec: %w", exec.ErrNotFound)}}}

	_, err := runner.NewBazel(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	var failed runner.RunFailedError
	require.ErrorAs(t, err, &failed)
	assert.True(t, failed.OfTheWorkspace())
	assert.Equal(t, "bazel was not found in the PATH: install Bazel (or Bazelisk) and try again", err.Error())
}

func TestRunAnalysis_ARunThatReachedItsTimeoutOrWasInterruptedSaysThat(t *testing.T) {
	timedOut, cancelTimeout := context.WithTimeout(t.Context(), 0)
	defer cancelTimeout()
	interrupted, cancel := context.WithCancel(t.Context())
	cancel()
	for name, each := range map[string]struct {
		ctx  func() context.Context
		want string
	}{
		"timeout":     {func() context.Context { return timedOut }, "the time allowed for the run (--timeout) ran out while bazel was working"},
		"interrupted": {func() context.Context { return interrupted }, "the run was interrupted while bazel was working"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeRunner{results: []fakeResult{{Err: errors.New("signal: killed")}}}

			_, err := runner.NewBazel(fake).RunAnalysis(each.ctx(), analysisConfig("//core/..."))

			assert.EqualError(t, err, each.want)
		})
	}
}

func TestRunAnalysis_AnyOtherFailureNamesTheFirstErrorOfBazelAndKeepsTheCommandForTheDetail(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("INFO: x\nERROR: something broke in the loading phase\nERROR: second\n"), Err: exitStatusError{2}}}}

	_, err := runner.NewBazel(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	var failed runner.RunFailedError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, "bazel failed: something broke in the loading phase", err.Error())
	assert.Contains(t, failed.Detail(), "bazel build")
	assert.Contains(t, failed.Detail(), "second")
}
