package runner_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

const workspaceOfTheCheck = "/work/shop"

type exitCodeError int

func (e exitCodeError) Error() string { return "exit status" }

func (e exitCodeError) ExitCode() int { return int(e) }

func stopped(output string) fakeResult {
	return fakeResult{Stderr: []byte(output), Err: exitCodeError(48)}
}

func TestCheckFiles_AGoodWorkspaceHasNoProblem(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("INFO: Build completed successfully, 0 total actions\n")}}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Empty(t, problems)
}

func TestCheckFiles_AsksBazelForTheAnalysisOnlyWithTheConfigsOfARun(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{}}}
	judged, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, BazelConfigs: []string{"remote", "ci"}}, "bep.json")
	require.NoError(t, err)

	_, err = bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, []string{"remote", "ci"}, ".gavel/gavel.yaml")

	require.NoError(t, err)
	require.Len(t, fake.calls, 1)
	args := fake.calls[0].Args
	assert.Equal(t, "bazel", fake.calls[0].Name)
	assert.Equal(t, workspaceOfTheCheck, fake.calls[0].Dir)
	assert.Equal(t, "build", args[0])
	assert.Contains(t, args, "--nobuild")
	assert.NotContains(t, strings.Join(args, " "), "--lockfile_mode")
	assertPlainText(t, args)
	for _, flag := range []string{"--config=remote", "--config=ci"} {
		assert.Contains(t, args, flag)
		assert.Contains(t, judged, flag)
	}
	assert.NotContains(t, strings.Join(args, " "), "--aspects")
	assert.Equal(t, []string{"--", "//:gavel_lint_config"}, args[len(args)-2:])
}

func TestCheckFiles_AModuleFileThatDoesNotParseIsOneProblemWithItsPlace(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{stopped(
		"ERROR: " + workspaceOfTheCheck + "/MODULE.bazel:15:1: syntax error at 'newline': expected expression\n" +
			"ERROR: Error computing the main repository mapping: error parsing MODULE.bazel file for <root>\n")}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, []string{"MODULE.bazel:15:1: syntax error at 'newline': expected expression"}, problems)
}

func TestCheckFiles_AModuleVersionThatNoRegistryHasIsOneLine(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{stopped(
		"ERROR: Error computing the main repository mapping: in module dependency chain <root> -> gavel_tools@9.9.9: module gavel_tools@9.9.9 not found in registries:\n" +
			"* https://raw.githubusercontent.com/gavelcode/registry/main/modules/gavel_tools/9.9.9/MODULE.bazel: not found\n" +
			"* https://bcr.bazel.build/modules/gavel_tools/9.9.9/MODULE.bazel: not found\n")}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Equal(t, "in module dependency chain MODULE.bazel -> gavel_tools@9.9.9: module gavel_tools@9.9.9 not found in registries: "+
		"https://raw.githubusercontent.com/gavelcode/registry/main/modules/gavel_tools/9.9.9/MODULE.bazel: not found; "+
		"https://bcr.bazel.build/modules/gavel_tools/9.9.9/MODULE.bazel: not found", problems[0])
	assert.NotContains(t, problems[0], "\n")
	assert.NotContains(t, problems[0], "ERROR")
}

func TestCheckFiles_AnImportOfAFileThatIsNotThereNamesTheBazelrc(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Err: exitCodeError(2), Stderr: []byte(
		"[INFO 22:45:06.885 src/main/cpp/option_processor.cc:437] Looking for the following rc files: /etc/bazel.bazelrc\n" +
			"[FATAL 22:45:06.886 src/main/cpp/blaze.cc:1255] Nonexistent path in import declaration in config file '" + workspaceOfTheCheck + "/.bazelrc': 'import %workspace%/nothere.bazelrc' (are you in your source checkout/WORKSPACE?)\n")}}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, []string{"Nonexistent path in import declaration in config file '.bazelrc': 'import %workspace%/nothere.bazelrc'"}, problems)
}

func TestCheckFiles_EveryConfigThatNoBazelrcDefinesIsToldWithTheFileThatNamesIt(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Err: exitCodeError(2), Stderr: []byte("ERROR: Config value 'first' is not defined in any .rc file\n")},
		{Err: exitCodeError(2), Stderr: []byte("ERROR: Config value 'second' is not defined in any .rc file\n")},
		{},
	}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, []string{"first", "second", "good"}, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, []string{
		"Config value 'first' is not defined in any .rc file (bazel_config of .gavel/gavel.yaml)",
		"Config value 'second' is not defined in any .rc file (bazel_config of .gavel/gavel.yaml)",
	}, problems)
	require.Len(t, fake.calls, 3)
	assert.Contains(t, fake.calls[0].Args, "--config=good")
	assert.NotContains(t, fake.calls[1].Args, "--config=first")
	assert.NotContains(t, fake.calls[2].Args, "--config=second")
	assert.Contains(t, fake.calls[2].Args, "--config=good")
}

func TestCheckFiles_ABazelVersionThatCannotBeDownloadedIsAProblemOfBazelversion(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Err: exitCodeError(1), Stderr: []byte(
		"2026/12/31 22:45:07 Downloading https://releases.bazel.build/9.9.99/release/bazel-9.9.99-darwin-arm64...\n" +
			"2026/12/31 22:45:07 Skipping basic authentication for releases.bazel.build because no credentials found in /home/me/.netrc\n" +
			"2026/12/31 22:45:07 could not download Bazel: failed to download bazel: HTTP GET https://releases.bazel.build/9.9.99/release/bazel-9.9.99-darwin-arm64 failed with error 404\n")}}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "could not download Bazel")
	assert.Contains(t, problems[0], "404")
	assert.Contains(t, problems[0], ".bazelversion")
	assert.NotContains(t, problems[0], "Skipping basic authentication")
}

func TestCheckFiles_ABazelThatStopsWithoutSayingWhyIsNotAGoodWorkspace(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Err: exitCodeError(37), Stderr: []byte("something unexpected\n")}}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "bazel stopped with exit code 37")
	assert.Contains(t, problems[0], "something unexpected")
}

func TestCheckFiles_ABazelThatCannotBeRunIsAnErrorAndNeverAGoodWorkspace(t *testing.T) {
	missing := &fakeRunner{results: []fakeResult{{Err: exec.ErrNotFound}}}

	problems, err := bazelOf(missing).CheckFiles(t.Context(), workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.Error(t, err)
	assert.Empty(t, problems)
	assert.Contains(t, err.Error(), "bazel was not found in the PATH")

	ended, cancel := context.WithCancel(t.Context())
	cancel()
	interrupted := &fakeRunner{results: []fakeResult{{Err: errors.New("signal: interrupt")}}}

	_, err = bazelOf(interrupted).CheckFiles(ended, workspaceOfTheCheck, nil, ".gavel/gavel.yaml")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not end")
}

func TestCheckFiles_AConfigThatABazelrcAsksForAndNoneDefinesIsToldOnceAndNotBlamedOnGavelYaml(t *testing.T) {
	undefined := fakeResult{Err: exitCodeError(2), Stderr: []byte("ERROR: Config value 'nope' is not defined in any .rc file\n")}
	fake := &fakeRunner{results: []fakeResult{undefined, undefined, undefined}}

	problems, err := bazelOf(fake).CheckFiles(t.Context(), workspaceOfTheCheck, []string{"remote"}, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, []string{"Config value 'nope' is not defined in any .rc file"}, problems)
	assert.Len(t, fake.calls, 1)
}

func TestCheckFiles_TheLockOfTheWorkspaceIsLeftAsItWasWhateverBazelDoes(t *testing.T) {
	cases := map[string]struct {
		before *string
		result fakeResult
	}{
		"rewritten":          {before: ptr("old lock"), result: fakeResult{}},
		"created":            {before: nil, result: fakeResult{}},
		"rewritten, failing": {before: ptr("old lock"), result: fakeResult{Err: exitCodeError(2), Stderr: []byte("ERROR: no\n")}},
		"created, failing":   {before: nil, result: fakeResult{Err: exitCodeError(2), Stderr: []byte("ERROR: no\n")}},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			lock := filepath.Join(workspace, "MODULE.bazel.lock")
			if each.before != nil {
				require.NoError(t, os.WriteFile(lock, []byte(*each.before), 0o644))
			}
			fake := &fakeRunner{results: []fakeResult{each.result}, runHook: func(string, []string) {
				require.NoError(t, os.WriteFile(lock, []byte("written by bazel"), 0o644))
			}}

			_, err := bazelOf(fake).CheckFiles(t.Context(), workspace, nil, ".gavel/gavel.yaml")

			require.NoError(t, err)
			data, readErr := os.ReadFile(lock)
			if each.before == nil {
				assert.ErrorIs(t, readErr, fs.ErrNotExist)
				return
			}
			require.NoError(t, readErr)
			assert.Equal(t, *each.before, string(data))
		})
	}
}

func TestCheckFiles_ALockThatCannotBeReadIsNeverDeletedNorWritten(t *testing.T) {
	workspace := t.TempDir()
	lock := filepath.Join(workspace, "MODULE.bazel.lock")
	require.NoError(t, os.Mkdir(lock, 0o755))

	problems, err := bazelOf(&fakeRunner{results: []fakeResult{stopped("ERROR: MODULE.bazel.lock (Is a directory)\n")}}).CheckFiles(t.Context(), workspace, nil, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, []string{"MODULE.bazel.lock (Is a directory)"}, problems)
	info, statErr := os.Stat(lock)
	require.NoError(t, statErr, "what validate could not read is still there")
	assert.True(t, info.IsDir())
}

func TestCheckFiles_ALockThatBazelDidNotChangeIsNotWrittenAgain(t *testing.T) {
	workspace := t.TempDir()
	lock := filepath.Join(workspace, "MODULE.bazel.lock")
	require.NoError(t, os.WriteFile(lock, []byte("lock"), 0o444))

	problems, err := bazelOf(&fakeRunner{results: []fakeResult{{}}}).CheckFiles(t.Context(), workspace, nil, ".gavel/gavel.yaml")

	require.NoError(t, err, "a read only lock that nobody changed needs no writing")
	assert.Empty(t, problems)
}

func ptr(text string) *string { return &text }
