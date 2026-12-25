package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeNpxPath = "/usr/bin/npx"

const lcovBody = "SF:app.ts\nDA:1,1\nend_of_record\n"

func vitestWorkspace(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "package.json"), []byte(`{"devDependencies":{"vitest":"^5.0.0"}}`), 0o644))
	return workspace
}

func withNpx(t *testing.T) {
	t.Helper()
	original := lookPathFunc
	lookPathFunc = func(string) (string, error) { return fakeNpxPath, nil }
	t.Cleanup(func() { lookPathFunc = original })
}

func quietLogger() (*slog.Logger, *bytes.Buffer) {
	var out bytes.Buffer
	return slog.New(slog.NewTextHandler(&out, nil)), &out
}

func exitStatus(t *testing.T, code int) error {
	t.Helper()
	err := exec.CommandContext(t.Context(), "sh", "-c", fmt.Sprintf("exit %d", code)).Run()
	require.Error(t, err)
	return fmt.Errorf("sh exit %d: %w", code, err)
}

func vitestWrites(t *testing.T, report string, lcov string) func(string, []string) {
	t.Helper()
	return func(_ string, args []string) {
		for _, arg := range args {
			if dir, ok := strings.CutPrefix(arg, "--coverage.reportsDirectory="); ok && lcov != "" {
				require.NoError(t, os.MkdirAll(dir, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "lcov.info"), []byte(lcov), 0o644))
			}
			if path, ok := strings.CutPrefix(arg, "--outputFile.json="); ok && report != "" {
				require.NoError(t, os.WriteFile(path, []byte(report), 0o644))
			}
		}
	}
}

func jsonReport(failedTests, failedSuites, totalTests, totalSuites int) string {
	return fmt.Sprintf(`{"success":%t,"numFailedTests":%d,"numFailedTestSuites":%d,"numTotalTests":%d,"numTotalTestSuites":%d,"testResults":[]}`,
		failedTests == 0 && failedSuites == 0, failedTests, failedSuites, totalTests, totalSuites)
}

func TestResolveProjectDir(t *testing.T) {
	tests := []struct {
		workspace string
		pattern   string
		want      string
	}{
		{"/ws", "//apps/web/...", "/ws/apps/web"},
		{"/ws", "//core/...", "/ws/core"},
		{"/ws", "//...", "/ws"},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			got := resolveProjectDir(tt.workspace, tt.pattern)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunJSCoverage_ProjectWithoutVitestIsNotRun(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "package.json"), []byte(`{"devDependencies":{"eslint":"^9"}}`), 0o644))
	withNpx(t)
	fake := &fakeRunner{}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, JSCoverageRun{}, run)
	assert.Empty(t, fake.calls)
}

func TestRunJSCoverage_NoPackageJSONIsNotRun(t *testing.T) {
	logger, _ := quietLogger()
	fake := &fakeRunner{}

	run, err := runJSCoverage(t.Context(), fake, t.TempDir(), "//apps/web/...", logger)

	require.NoError(t, err)
	assert.Equal(t, JSCoverageRun{}, run)
	assert.Empty(t, fake.calls)
}

func TestUsesVitest(t *testing.T) {
	write := func(t *testing.T, path, body string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	}
	t.Run("dependency of the project", func(t *testing.T) {
		ws := t.TempDir()
		write(t, filepath.Join(ws, "apps/web/package.json"), `{"dependencies":{"vitest":"1"}}`)
		assert.True(t, usesVitest(ws, filepath.Join(ws, "apps/web")))
	})
	t.Run("dev dependency of a parent", func(t *testing.T) {
		ws := t.TempDir()
		write(t, filepath.Join(ws, "package.json"), `{"devDependencies":{"vitest":"1"}}`)
		write(t, filepath.Join(ws, "apps/web/package.json"), `{}`)
		assert.True(t, usesVitest(ws, filepath.Join(ws, "apps/web")))
	})
	t.Run("binary installed in a parent", func(t *testing.T) {
		ws := t.TempDir()
		write(t, filepath.Join(ws, "node_modules/.bin/vitest"), "")
		write(t, filepath.Join(ws, "apps/web/package.json"), `{}`)
		assert.True(t, usesVitest(ws, filepath.Join(ws, "apps/web")))
	})
	t.Run("declared above the workspace does not count", func(t *testing.T) {
		outer := t.TempDir()
		write(t, filepath.Join(outer, "package.json"), `{"devDependencies":{"vitest":"1"}}`)
		ws := filepath.Join(outer, "ws")
		write(t, filepath.Join(ws, "package.json"), `{}`)
		assert.False(t, usesVitest(ws, ws))
	})
	t.Run("broken package.json", func(t *testing.T) {
		ws := t.TempDir()
		write(t, filepath.Join(ws, "package.json"), `{`)
		assert.False(t, usesVitest(ws, ws))
	})
}

func TestRunJSCoverage_NpxNotFoundIsIncomplete(t *testing.T) {
	workspace := vitestWorkspace(t)
	original := lookPathFunc
	lookPathFunc = func(string) (string, error) { return "", fmt.Errorf("not found") }
	t.Cleanup(func() { lookPathFunc = original })
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), &fakeRunner{}, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsIncomplete, run.Tests)
	require.Error(t, run.Warning)
	assert.Contains(t, run.Warning.Error(), "npx not found")
	assert.Contains(t, logged.String(), "npx not found")
}

func TestRunJSCoverage_PassedKeepsCoverage(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Stdout: []byte("vitest ok\n")}},
		runHook: vitestWrites(t, jsonReport(0, 0, 4, 1), lcovBody),
	}
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsPassed, run.Tests)
	require.NoError(t, run.Warning)
	assert.Contains(t, string(run.Data), "SF:app.ts")
	assert.Empty(t, logged.String())
}

func TestRunJSCoverage_AsksForTheReportAndCoverageOnFailure(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{}}}
	logger, _ := quietLogger()

	_, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	require.Len(t, fake.calls, 1)
	args := fake.calls[0].Args
	assert.Contains(t, args, "--coverage.reportOnFailure")
	assert.Contains(t, args, "--reporter=default")
	assert.Contains(t, args, "--reporter=json")
	var outputFile string
	for _, arg := range args {
		if path, ok := strings.CutPrefix(arg, "--outputFile.json="); ok {
			outputFile = path
		}
	}
	assert.NotEmpty(t, outputFile)
}

func TestRunJSCoverage_FailedTestsKeepCoverageAndSayWhy(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Stdout: []byte("FAIL src/a.test.ts > adds\nAssertionError: expected 1 to be 2\n"), Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, jsonReport(5, 0, 9, 3), lcovBody),
	}
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsFailed, run.Tests)
	require.ErrorIs(t, run.Warning, ErrCoverageTestsFailed)
	assert.Contains(t, string(run.Data), "SF:app.ts")
	assert.Contains(t, logged.String(), "AssertionError: expected 1 to be 2")
	assert.Contains(t, logged.String(), "level=WARN")
}

func TestRunJSCoverage_FailedFilesAreFailed(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, jsonReport(0, 1, 0, 2), ""),
	}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsFailed, run.Tests)
}

func TestRunJSCoverage_NoTestFilesIsNotRun(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, jsonReport(0, 0, 0, 0), ""),
	}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsNotRun, run.Tests)
	require.ErrorIs(t, run.Warning, ErrCoverageNoTests)
}

func TestRunJSCoverage_NoTestFilesWithoutReportIsNotRun(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("No test files found, exiting with code 1\n"), Err: exitStatus(t, 1)}}}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsNotRun, run.Tests)
	require.ErrorIs(t, run.Warning, ErrCoverageNoTests)
}

func TestRunJSCoverage_ThresholdNotMetIsPassed(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Stderr: []byte("ERROR: Coverage for lines (71%) does not meet global threshold (80%)\n"), Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, jsonReport(0, 0, 9, 3), lcovBody),
	}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsPassed, run.Tests)
	require.NoError(t, run.Warning)
	assert.NotNil(t, run.Data)
}

func TestRunJSCoverage_OnlyTheThresholdLineOfVitestItselfMakesAGreenReportPass(t *testing.T) {
	const line = "ERROR: Coverage for lines (71%) does not meet global threshold (80%)\n"
	cases := map[string]struct {
		written fakeResult
		want    TestOutcome
	}{
		"printed by vitest":             {fakeResult{Stderr: []byte("\n" + line)}, TestsPassed},
		"with colours":                  {fakeResult{Stderr: []byte("\x1b[31m" + strings.TrimSpace(line) + "\x1b[39m\n")}, TestsPassed},
		"of one file":                   {fakeResult{Stderr: []byte("ERROR: Coverage for branches (0%) does not meet threshold (50%) for src/a.ts\n")}, TestsPassed},
		"of uncovered lines":            {fakeResult{Stderr: []byte("ERROR: Uncovered lines (12) exceed global threshold (10)\n")}, TestsPassed},
		"on the standard output":        {fakeResult{Stdout: []byte(line)}, TestsFailed},
		"inside another text":           {fakeResult{Stderr: []byte("the total does not meet the order\n")}, TestsFailed},
		"in the middle of another line": {fakeResult{Stderr: []byte("log " + line)}, TestsFailed},
	}
	for name, example := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := vitestWorkspace(t)
			withNpx(t)
			example.written.Err = exitStatus(t, 1)
			fake := &fakeRunner{results: []fakeResult{example.written}, runHook: vitestWrites(t, jsonReport(0, 0, 9, 3), lcovBody)}
			logger, _ := quietLogger()

			run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

			require.NoError(t, err)
			assert.Equal(t, example.want, run.Tests)
		})
	}
}

func TestRunJSCoverage_AnUnhandledErrorIsNotHiddenByAThresholdNotMet(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Stderr: []byte("Unhandled Errors\nVitest caught 1 unhandled error during the test run.\nERROR: Coverage for lines (71%) does not meet global threshold (80%)\n"), Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, jsonReport(0, 0, 9, 3), lcovBody),
	}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsFailed, run.Tests)
	require.ErrorIs(t, run.Warning, ErrCoverageTestsFailed)
}

func TestRunJSCoverage_UnhandledErrorWithAGreenReportIsFailed(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Stderr: []byte("Unhandled Rejection: boom\n"), Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, jsonReport(0, 0, 9, 3), ""),
	}
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsFailed, run.Tests)
	assert.Contains(t, logged.String(), "Unhandled Rejection: boom")
}

func TestRunJSCoverage_ExitOneWithoutReportIsIncomplete(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("segfault\n"), Err: exitStatus(t, 1)}}}
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsIncomplete, run.Tests)
	require.Error(t, run.Warning)
	assert.Contains(t, logged.String(), "segfault")
}

func TestRunJSCoverage_UnreadableReportIsIncomplete(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{
		results: []fakeResult{{Err: exitStatus(t, 1)}},
		runHook: vitestWrites(t, "{not json", ""),
	}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsIncomplete, run.Tests)
}

func TestRunJSCoverage_OtherExitCodeIsIncomplete(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("killed\n"), Err: exitStatus(t, 137)}}}
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsIncomplete, run.Tests)
	assert.Contains(t, logged.String(), "killed")
}

func TestRunJSCoverage_RunThatCouldNotStartIsIncomplete(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{Err: errors.New("fork/exec: resource temporarily unavailable")}}}
	logger, logged := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Equal(t, TestsIncomplete, run.Tests)
	assert.Contains(t, logged.String(), "resource temporarily unavailable")
}

func TestRunJSCoverage_LogsOnlyTheLastTwentyLines(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	var out strings.Builder
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&out, "line-%02d\n", i)
	}
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte(out.String()), Err: exitStatus(t, 137)}}}
	logger, logged := quietLogger()

	_, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Contains(t, logged.String(), "line-50")
	assert.Contains(t, logged.String(), "line-31")
	assert.NotContains(t, logged.String(), "line-30")
}

func TestRunJSCoverage_CancelledContextStopsTheRun(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	fake := &fakeRunner{results: []fakeResult{{Err: errors.New("signal: killed")}}}
	logger, _ := quietLogger()

	_, err := runJSCoverage(ctx, fake, workspace, "//...", logger)

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestRunJSCoverage_NoCoverageFileKeepsTheOutcome(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("ok\n")}}, runHook: vitestWrites(t, jsonReport(0, 0, 1, 1), "")}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Nil(t, run.Data)
	assert.Equal(t, TestsPassed, run.Tests)
}

func TestRunJSCoverage_EmptyCoverageFileIsNoData(t *testing.T) {
	workspace := vitestWorkspace(t)
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("ok\n")}}}
	fake.runHook = func(dir string, args []string) {
		for _, arg := range args {
			if coverageDir, ok := strings.CutPrefix(arg, "--coverage.reportsDirectory="); ok {
				require.NoError(t, os.MkdirAll(coverageDir, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(coverageDir, "lcov.info"), nil, 0o644))
			}
		}
	}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, "//...", logger)

	require.NoError(t, err)
	assert.Nil(t, run.Data)
}

func vitestProjectIn(t *testing.T, folder string) string {
	t.Helper()
	workspace := t.TempDir()
	dir := filepath.Join(workspace, filepath.FromSlash(folder))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"devDependencies":{"vitest":"^5.0.0"}}`), 0o644))
	return workspace
}

func coverageOfVitest(t *testing.T, workspace, target, lcov string) string {
	t.Helper()
	withNpx(t)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: vitestWrites(t, jsonReport(0, 0, 4, 1), lcov)}
	logger, _ := quietLogger()

	run, err := runJSCoverage(t.Context(), fake, workspace, target, logger)

	require.NoError(t, err)
	return string(run.Data)
}

func TestRunJSCoverage_FilesOfAProjectInASubfolderAreNamedFromTheWorkspace(t *testing.T) {
	workspace := vitestProjectIn(t, "apps/web")

	data := coverageOfVitest(t, workspace, "//apps/web/...", "SF:src/app/App.tsx\nDA:1,1\nend_of_record\nSF:src/main.tsx\nDA:2,0\nend_of_record\n")

	assert.Equal(t, "SF:apps/web/src/app/App.tsx\nDA:1,1\nend_of_record\nSF:apps/web/src/main.tsx\nDA:2,0\nend_of_record\n", data)
}

func TestRunJSCoverage_FilesOfAProjectInTheRootAreAsVitestWritesThem(t *testing.T) {
	workspace := vitestWorkspace(t)

	data := coverageOfVitest(t, workspace, "//...", "SF:src/app/App.tsx\nDA:1,1\nend_of_record\n")

	assert.Equal(t, "SF:src/app/App.tsx\nDA:1,1\nend_of_record\n", data)
}

func TestRunJSCoverage_AnAbsoluteFileInsideTheWorkspaceIsMadeRelativeToIt(t *testing.T) {
	workspace := vitestProjectIn(t, "apps/web")
	absolute := filepath.Join(workspace, "apps", "web", "src", "a.ts")

	data := coverageOfVitest(t, workspace, "//apps/web/...", "SF:"+absolute+"\nDA:1,1\nend_of_record\n")

	assert.Equal(t, "SF:apps/web/src/a.ts\nDA:1,1\nend_of_record\n", data)
}

func TestRunJSCoverage_AFileOutsideTheWorkspaceIsLeftAsItIs(t *testing.T) {
	workspace := vitestProjectIn(t, "apps/web")
	outside := filepath.Join(t.TempDir(), "elsewhere.ts")

	data := coverageOfVitest(t, workspace, "//apps/web/...", "SF:"+outside+"\nDA:1,1\nend_of_record\nSF:../../../outside.ts\nDA:1,1\nend_of_record\n")

	assert.Equal(t, "SF:"+outside+"\nDA:1,1\nend_of_record\nSF:../../../outside.ts\nDA:1,1\nend_of_record\n", data)
}

func TestRunJSCoverage_OnlyTheNameOfTheFileChanges(t *testing.T) {
	workspace := vitestProjectIn(t, "web")

	data := coverageOfVitest(t, workspace, "//web/...", "TN:\nSF:src/a.ts\nFN:1,fn\nFNDA:1,fn\nDA:1,1\nLF:1\nLH:1\nend_of_record")

	assert.Equal(t, "TN:\nSF:web/src/a.ts\nFN:1,fn\nFNDA:1,fn\nDA:1,1\nLF:1\nLH:1\nend_of_record", data)
}
