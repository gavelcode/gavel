package runner_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func leavesTheScratchFolderUnremovable(t *testing.T, emptyStream func(string, []string)) func(string, []string) {
	t.Helper()
	return func(dir string, args []string) {
		emptyStream(dir, args)
		for _, arg := range args {
			stream, ok := strings.CutPrefix(arg, "--build_event_json_file=")
			if !ok {
				continue
			}
			locked := filepath.Join(filepath.Dir(stream), "locked")
			require.NoError(t, os.Mkdir(locked, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(locked, "kept"), []byte("x"), 0o600))
			require.NoError(t, os.Chmod(locked, 0o500))
			t.Cleanup(func() {
				require.NoError(t, os.Chmod(locked, 0o755))
				require.NoError(t, os.RemoveAll(filepath.Dir(stream)))
			})
		}
	}
}

func loggedTo(buffer *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buffer, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func TestRunAnalysis_AScratchFolderThatCannotBeRemovedIsAWarningAndTheResultStays(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: leavesTheScratchFolderUnremovable(t, emptyBEP(t))}
	var logged bytes.Buffer

	result, err := runner.NewBazel(fake, loggedTo(&logged)).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//..."}})

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Contains(t, logged.String(), "gavel-analysis-")
	assert.Contains(t, logged.String(), "permission denied")
}

func TestRunBridge_AScratchFolderThatCannotBeRemovedIsAWarningAndTheResultStays(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/scripts.todo.sarif", `{"runs":[]}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: leavesTheScratchFolderUnremovable(t, bepHook(t, dir, []string{"app/scripts.todo.sarif"}, false))}
	var logged bytes.Buffer

	result, err := runner.NewBazel(fake, loggedTo(&logged)).RunBridge(t.Context(), bridgeConfig())

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Len(t, result.Files, 1)
	assert.Contains(t, logged.String(), "gavel-bridge-")
	assert.Contains(t, logged.String(), "permission denied")
}

func TestNewBazel_WithoutALoggerIsAProgrammingError(t *testing.T) {
	assert.Panics(t, func() { runner.NewBazel(&fakeRunner{}, nil) })
}
