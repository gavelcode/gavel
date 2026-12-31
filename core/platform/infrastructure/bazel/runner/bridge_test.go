package runner_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type bepStream struct {
	dir           string
	reported      []string
	nested        bool
	execRoot      bool
	bytestream    bool
	workspaceLast bool
	testLCOV      []string
	testLabels    []string
	lcovRemote    bool
	testResults   []testResultSpec
	aspect        string
	label         string
}

type testResultSpec struct {
	label   string
	run     int
	shard   int
	attempt int
	lcov    string
	remote  bool
}

func bepHook(t *testing.T, dir string, reported []string, nested bool) func(string, []string) {
	t.Helper()
	return bepStream{dir: dir, reported: reported, nested: nested}.hook(t)
}

func emptyBEP(t *testing.T) func(string, []string) {
	t.Helper()
	return bepHook(t, t.TempDir(), nil, false)
}

func (s bepStream) hook(t *testing.T) func(string, []string) {
	t.Helper()
	return func(_ string, args []string) {
		var bepPath string
		for _, arg := range args {
			if value, ok := strings.CutPrefix(arg, "--build_event_json_file="); ok {
				bepPath = value
			}
		}
		require.NotEmpty(t, bepPath, "runs must ask bazel for the build event stream")
		prefix := []string{"bazel-out", "k8-fastbuild", "bin"}
		var lines []string
		workspace := mustJSON(t, map[string]any{"id": map[string]any{"workspace": map[string]any{}}, "workspaceInfo": map[string]any{"localExecRoot": s.dir}})
		if s.execRoot && !s.workspaceLast {
			lines = append(lines, workspace)
		}
		files := make([]map[string]any, 0, len(s.reported))
		for _, name := range s.reported {
			file := map[string]any{"name": name, "uri": "file://" + filepath.Join(s.dir, name)}
			if s.execRoot {
				file["pathPrefix"] = prefix
				file["uri"] = "file://" + filepath.Join(s.dir, filepath.Join(prefix...), name)
			}
			if s.bytestream {
				file["uri"] = "bytestream://remote.example/blobs/abc/123"
			}
			files = append(files, file)
		}
		leaf := map[string]any{"id": map[string]any{"namedSet": map[string]any{"id": "0"}}, "namedSetOfFiles": map[string]any{"files": files}}
		sets := []map[string]any{{"id": "0"}}
		lines = append(lines, mustJSON(t, leaf))
		if s.nested {
			parent := map[string]any{"id": map[string]any{"namedSet": map[string]any{"id": "1"}}, "namedSetOfFiles": map[string]any{"fileSets": []map[string]any{{"id": "0"}}}}
			lines = append(lines, mustJSON(t, parent))
			sets = []map[string]any{{"id": "1"}}
		}
		aspect := "//tools/lint:todo.bzl%todo_gavel"
		if s.aspect != "" {
			aspect = s.aspect
		}
		label := "//app:scripts"
		if s.label != "" {
			label = s.label
		}
		completed := map[string]any{
			"id": map[string]any{"targetCompleted": map[string]any{"label": label, "aspect": aspect}},
			"completed": map[string]any{"success": true, "outputGroup": []map[string]any{
				{"name": "gavel_submissions", "fileSets": sets},
				{"name": "other_group", "fileSets": []map[string]any{{"id": "9"}}},
			}},
		}
		lines = append(lines, mustJSON(t, completed))
		if s.execRoot && s.workspaceLast {
			lines = append(lines, workspace)
		}
		for index, lcov := range s.testLCOV {
			label := "//app:app_test"
			if index < len(s.testLabels) {
				label = s.testLabels[index]
			}
			uri := "file://" + lcov
			if s.lcovRemote {
				uri = "bytestream://remote.example/blobs/cov/9"
			}
			result := map[string]any{
				"id": map[string]any{"testResult": map[string]any{"label": label, "run": 1, "shard": 1, "attempt": 1}},
				"testResult": map[string]any{"status": "PASSED", "testActionOutput": []map[string]any{
					{"name": "test.log", "uri": "file:///logs/test.log"},
					{"name": "test.lcov", "uri": uri},
				}},
			}
			lines = append(lines, mustJSON(t, result))
		}
		for _, spec := range s.testResults {
			uri := "file://" + spec.lcov
			if spec.remote {
				uri = "bytestream://remote.example/blobs/cov/9"
			}
			result := map[string]any{
				"id": map[string]any{"testResult": map[string]any{"label": spec.label, "run": spec.run, "shard": spec.shard, "attempt": spec.attempt}},
				"testResult": map[string]any{"status": "PASSED", "testActionOutput": []map[string]any{
					{"name": "test.lcov", "uri": uri},
				}},
			}
			lines = append(lines, mustJSON(t, result))
		}
		require.NoError(t, os.WriteFile(bepPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	}
}

func indexOf(args []string, want string) int {
	for i, arg := range args {
		if arg == want {
			return i
		}
	}
	return -1
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return string(data)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func bridgeConfig() runner.BridgeConfig {
	return runner.BridgeConfig{
		Workspace:   "/ws",
		Targets:     []string{"//app/...", "-//app/gen/..."},
		Aspect:      "//tools/lint:todo.bzl%todo_gavel",
		SARIFSuffix: ".todo.sarif",
		BuildFlags:  []string{"--define=X=1"},
	}
}

func TestRunBridgeBuildsTheAspectWithItsOwnOutputGroupAndFlags(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/scripts.todo.sarif", `{"runs":[]}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"app/scripts.todo.sarif"}, false)}
	config := bridgeConfig()
	config.BazelConfigs = []string{"ci"}

	_, err := bazelOf(fake).RunBridge(t.Context(), config)

	require.NoError(t, err)
	require.Len(t, fake.calls, 1)
	args := fake.calls[0].Args
	assert.Equal(t, "/ws", fake.calls[0].Dir)
	assert.Equal(t, "build", args[0])
	assert.Contains(t, args, "--config=ci")
	assert.Contains(t, args, "--aspects=//tools/lint:todo.bzl%todo_gavel")
	assert.Contains(t, args, "--output_groups=gavel_submissions")
	assert.Contains(t, args, "--define=X=1")
	assert.Contains(t, args, "--remote_download_toplevel")
	separator := indexOf(args, "--")
	require.NotEqual(t, -1, separator)
	assert.Equal(t, []string{"//app/...", "-//app/gen/..."}, args[separator+1:])
}

func TestRunBridgeCollectsOnlyFilesThisBuildReported(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/scripts.todo.sarif", `{"fresh":true}`)
	writeFile(t, dir, "old/stale.todo.sarif", `{"stale":true}`)
	writeFile(t, dir, "app/other.lint.sarif", `{"other":true}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"app/scripts.todo.sarif", "app/other.lint.sarif"}, false)}

	result, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.NoError(t, err)
	require.Len(t, result.Files, 1, "stale files left in bazel-bin and other suffixes are never read")
	assert.Equal(t, "app/scripts.todo.sarif", result.Files[0].Name)
	assert.JSONEq(t, `{"fresh":true}`, string(result.Files[0].Data))
}

func TestRunBridgeFollowsNestedFileSets(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/scripts.todo.sarif", `{"runs":[]}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"app/scripts.todo.sarif"}, true)}

	result, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.NoError(t, err)
	assert.Len(t, result.Files, 1)
}

func TestRunBridgeFailsWhenTheBuildFails(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/scripts.todo.sarif", `{"runs":[]}`)
	fake := &fakeRunner{
		results: []fakeResult{{Stderr: []byte("ERROR: aspect exploded\nline2"), Err: errors.New("exit status 1")}},
		runHook: bepHook(t, dir, []string{"app/scripts.todo.sarif"}, false),
	}

	result, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	assert.Nil(t, result, "a failed build is never half-trusted")
	assert.Contains(t, err.Error(), "bazel build failed")
	assert.Contains(t, err.Error(), "aspect exploded")
}

func TestRunBridgeFailsWhenNoSARIFWithTheSuffixWasProduced(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/other.lint.sarif", `{}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"app/other.lint.sarif"}, false)}

	_, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no SARIF files")
	assert.Contains(t, err.Error(), ".todo.sarif")
	assert.Contains(t, err.Error(), "gavel_submissions")
}

func TestRunBridgeBoundsTheBuildOutputInTheFailureReason(t *testing.T) {
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, fmt.Sprintf("noise %d", i))
	}
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte(strings.Join(lines, "\n")), Err: errors.New("exit status 1")}}, runHook: bepHook(t, t.TempDir(), nil, false)}

	_, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "noise 99")
	assert.NotContains(t, err.Error(), "noise 0\n")
}

func TestRunBridgeSaysWhyTheBuildFailedInOneLine(t *testing.T) {
	stderr := "INFO: Analyzed 3 targets\nERROR: /ws/app/BUILD:4:10: Compiling app/main.go failed: undefined: Missing\n" +
		"ERROR: Build did NOT complete successfully\nFAILED: Build did NOT complete successfully\n"
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte(stderr), Err: errors.New("exit status 1")}}}

	_, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	assert.Equal(t, "bazel build failed (exit status 1): /ws/app/BUILD:4:10: Compiling app/main.go failed: undefined: Missing", err.Error())
}

func TestRunBridgeSaysTheLastLineWhenBazelGaveNoError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("some noise\nthe server terminated\n"), Err: errors.New("exit status 37")}}}

	_, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	assert.Equal(t, "bazel build failed (exit status 37): the server terminated", err.Error())
}

func TestRunBridgeGivesTheRestOfTheOutputToTheDebugLog(t *testing.T) {
	var logged bytes.Buffer
	config := bridgeConfig()
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("ERROR: first\nERROR: second\n"), Err: errors.New("exit status 1")}}}

	logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))

	_, err := runner.NewBazel(fake, logger).RunBridge(t.Context(), config)

	require.Error(t, err)
	assert.Contains(t, logged.String(), "second")
	assert.NotContains(t, err.Error(), "second")
}
