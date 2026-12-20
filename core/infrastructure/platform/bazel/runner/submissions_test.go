package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBuildEventFileCreatesAScratchDirThatCleanupRemoves(t *testing.T) {
	bepPath, cleanup, err := newBuildEventFile("gavel-test-")

	require.NoError(t, err)
	dir := filepath.Dir(bepPath)
	info, statErr := os.Stat(dir)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Equal(t, "bep.json", filepath.Base(bepPath))

	cleanup()

	_, statErr = os.Stat(dir)
	assert.True(t, os.IsNotExist(statErr))
}

func TestSubmissionFilesNonLocalURIWithoutExecRootIsAnError(t *testing.T) {
	dir := t.TempDir()
	bepPath := filepath.Join(dir, "bep.json")
	stream := bepStream{dir: dir, reported: []string{"a.sarif"}, bytestream: true}
	stream.hook(t)("", []string{"--build_event_json_file=" + bepPath})

	_, err := submissionFiles(bepPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a local file")
}

func TestSubmissionFilesResolveThroughTheExecRootWhateverTheEventOrder(t *testing.T) {
	for _, last := range []bool{false, true} {
		dir := t.TempDir()
		bepPath := filepath.Join(dir, "bep.json")
		stream := bepStream{dir: dir, reported: []string{"a/b.sarif"}, bytestream: true, execRoot: true, workspaceLast: last}
		stream.hook(t)("", []string{"--build_event_json_file=" + bepPath})

		files, err := submissionFiles(bepPath)

		require.NoError(t, err)
		require.Len(t, files, 1)
		assert.Equal(t, filepath.Join(dir, "bazel-out", "k8-fastbuild", "bin", "a", "b.sarif"), files[0].path)
		assert.Equal(t, "a/b.sarif", files[0].name)
	}
}

func TestSubmissionFilesComeBackInNameOrderWhateverTheBuildReported(t *testing.T) {
	dir := t.TempDir()
	bepPath := filepath.Join(dir, "bep.json")
	stream := bepStream{dir: dir, reported: []string{"b/z.sarif", "a/y.sarif", "b/a.sarif"}}
	stream.hook(t)("", []string{"--build_event_json_file=" + bepPath})

	files, err := submissionFiles(bepPath)

	require.NoError(t, err)
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.name)
	}
	assert.Equal(t, []string{"a/y.sarif", "b/a.sarif", "b/z.sarif"}, names)
}
