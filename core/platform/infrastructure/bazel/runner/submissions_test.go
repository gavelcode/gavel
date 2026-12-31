package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunBridgeUsesAScratchDirThatIsRemovedWhenTheRunEnds(t *testing.T) {
	dir := t.TempDir()
	var scratch string
	stream := bepStream{dir: dir}.hook(t)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: func(workdir string, args []string) {
		stream(workdir, args)
		for _, arg := range args {
			if value, ok := strings.CutPrefix(arg, "--build_event_json_file="); ok {
				scratch = filepath.Dir(value)
				assert.Equal(t, "bep.json", filepath.Base(value))
				info, err := os.Stat(scratch)
				require.NoError(t, err)
				assert.True(t, info.IsDir())
			}
		}
	}}

	_, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	require.NotEmpty(t, scratch)
	_, statErr := os.Stat(scratch)
	assert.True(t, os.IsNotExist(statErr))
}

func TestRunBridgeFilesThatAreNotLocalAndHaveNoExecRootAreAnError(t *testing.T) {
	dir := t.TempDir()
	stream := bepStream{dir: dir, reported: []string{"a.todo.sarif"}, bytestream: true}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	_, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a local file")
}

func TestRunBridgeResolvesFilesThroughTheExecRootWhateverTheEventOrder(t *testing.T) {
	for _, last := range []bool{false, true} {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "bazel-out", "k8-fastbuild", "bin"), "a/b.todo.sarif", `{"runs":[]}`)
		stream := bepStream{dir: dir, reported: []string{"a/b.todo.sarif"}, bytestream: true, execRoot: true, workspaceLast: last}
		fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

		result, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "a/b.todo.sarif", result.Files[0].Name)
		assert.Equal(t, `{"runs":[]}`, string(result.Files[0].Data))
	}
}

func TestRunBridgeFilesComeBackInNameOrderWhateverTheBuildReported(t *testing.T) {
	dir := t.TempDir()
	reported := []string{"b/z.todo.sarif", "a/y.todo.sarif", "b/a.todo.sarif"}
	for _, name := range reported {
		writeFile(t, dir, name, `{}`)
	}
	stream := bepStream{dir: dir, reported: reported}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.NoError(t, err)
	names := make([]string, 0, len(result.Files))
	for _, file := range result.Files {
		names = append(names, file.Name)
	}
	assert.Equal(t, []string{"a/y.todo.sarif", "b/a.todo.sarif", "b/z.todo.sarif"}, names)
}

func TestRunBridgeFilesSayWhichTargetReportedThem(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a/b.todo.sarif", `{}`)
	stream := bepStream{dir: dir, reported: []string{"a/b.todo.sarif"}, label: "//a:b"}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunBridge(t.Context(), bridgeConfig())

	require.NoError(t, err)
	require.Len(t, result.Files, 1)
	assert.Equal(t, []string{"//a:b"}, result.Files[0].Labels)
}

func TestRunAnalysisFilesSayWhichTargetReportedThem(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.golangci.sarif", `{"runs":[]}`)
	stream := bepStream{dir: dir, reported: []string{"core/core.golangci.sarif"}, label: "//core:core"}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["golangci"], 1)
	assert.Equal(t, []string{"//core:core"}, result.SARIFFiles["golangci"][0].Labels)
}
