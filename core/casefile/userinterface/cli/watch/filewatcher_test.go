package watch_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/userinterface/cli/watch"
)

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

type changes struct {
	mu    sync.Mutex
	files map[string]bool
}

func (c *changes) record(_ context.Context, files []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.files == nil {
		c.files = map[string]bool{}
	}
	for _, file := range files {
		c.files[file] = true
	}
	return nil
}

func (c *changes) has(file string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files[file]
}

func runWatcher(t *testing.T, root string, onChange func(context.Context, []string) error) (*watch.FileWatcher, context.CancelFunc, <-chan error) {
	t.Helper()
	watcher, err := watch.NewFileWatcher(root, 10*time.Millisecond, onChange, quietLog)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- watcher.Run(ctx) }()
	return watcher, cancel, errCh
}

func touchUntilSeen(t *testing.T, seen *changes, marker string) {
	t.Helper()
	require.Eventually(t, func() bool {
		require.NoError(t, os.WriteFile(marker, []byte("package x"), 0o644))
		return seen.has(marker)
	}, 5*time.Second, 20*time.Millisecond)
}

func TestFileWatcherStopsWhenTheContextIsCancelled(t *testing.T) {
	_, cancel, errCh := runWatcher(t, t.TempDir(), (&changes{}).record)

	cancel()

	require.NoError(t, <-errCh)
}

func TestFileWatcherReportsAChangedFile(t *testing.T) {
	dir := t.TempDir()
	seen := &changes{}
	_, cancel, errCh := runWatcher(t, dir, seen.record)
	defer cancel()

	touchUntilSeen(t, seen, filepath.Join(dir, "test.go"))

	cancel()
	require.NoError(t, <-errCh)
}

func TestFileWatcherWatchesADirectoryCreatedAfterItStarted(t *testing.T) {
	dir := t.TempDir()
	seen := &changes{}
	_, cancel, errCh := runWatcher(t, dir, seen.record)
	defer cancel()
	touchUntilSeen(t, seen, filepath.Join(dir, "ready.go"))

	nested := filepath.Join(dir, "newpkg", "inner")
	require.NoError(t, os.MkdirAll(nested, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(nested, "deep.go"), []byte("x"), 0o644))
	touchUntilSeen(t, seen, filepath.Join(nested, "marker.go"))

	cancel()
	require.NoError(t, <-errCh)
}

func TestFileWatcherReportsTheFilesOfADirectoryThatAppearsWithContent(t *testing.T) {
	dir := t.TempDir()
	seen := &changes{}
	_, cancel, errCh := runWatcher(t, dir, seen.record)
	defer cancel()
	touchUntilSeen(t, seen, filepath.Join(dir, "ready.go"))

	staged := filepath.Join(t.TempDir(), "moved")
	require.NoError(t, os.MkdirAll(filepath.Join(staged, "node_modules"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(staged, "sub"), 0o755))
	for _, name := range []string{"top.go", filepath.Join("sub", "deep.go"), filepath.Join("node_modules", "skip.js")} {
		require.NoError(t, os.WriteFile(filepath.Join(staged, name), []byte("x"), 0o644))
	}
	moved := filepath.Join(dir, "moved")
	require.NoError(t, os.Rename(staged, moved))

	require.Eventually(t, func() bool {
		return seen.has(filepath.Join(moved, "top.go")) && seen.has(filepath.Join(moved, "sub", "deep.go"))
	}, 5*time.Second, 20*time.Millisecond)
	assert.False(t, seen.has(filepath.Join(moved, "node_modules", "skip.js")))

	cancel()
	require.NoError(t, <-errCh)
}

func TestFileWatcherIgnoresHiddenBazelAndNodeModulesDirectories(t *testing.T) {
	dir := t.TempDir()
	ignored := make([]string, 0, 3)
	for _, name := range []string{".hidden", "bazel-out", "node_modules"} {
		require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0o755))
		ignored = append(ignored, filepath.Join(dir, name, "file.go"))
	}
	seen := &changes{}
	_, cancel, errCh := runWatcher(t, dir, seen.record)
	defer cancel()
	for _, file := range ignored {
		require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	}

	touchUntilSeen(t, seen, filepath.Join(dir, "visible.go"))

	for _, file := range ignored {
		assert.False(t, seen.has(file), file)
	}
	cancel()
	require.NoError(t, <-errCh)
}

func TestFileWatcherWatchesTheExistingTreeButNotItsIgnoredDirectories(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src", "pkg"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o755))
	seen := &changes{}
	_, cancel, errCh := runWatcher(t, dir, seen.record)
	defer cancel()
	nested := filepath.Join(dir, "src", "pkg", "lib.go")
	hidden := filepath.Join(dir, ".git", "objects", "obj")

	require.NoError(t, os.WriteFile(hidden, []byte("x"), 0o644))
	touchUntilSeen(t, seen, nested)

	assert.False(t, seen.has(hidden))
	cancel()
	require.NoError(t, <-errCh)
}

func TestFileWatcherStopsWhenReportingAChangeFails(t *testing.T) {
	dir := t.TempDir()
	cause := errors.New("output closed")
	_, cancel, errCh := runWatcher(t, dir, func(context.Context, []string) error { return cause })
	defer cancel()

	require.Eventually(t, func() bool {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("x"), 0o644))
		select {
		case err := <-errCh:
			require.ErrorIs(t, err, cause)
			return true
		default:
			return false
		}
	}, 5*time.Second, 20*time.Millisecond)
}

func TestFileWatcherFailsWhenItCannotWatchTheTree(t *testing.T) {
	watcher, err := watch.NewFileWatcher(t.TempDir(), 10*time.Millisecond, (&changes{}).record, quietLog)
	require.NoError(t, err)
	require.NoError(t, watcher.CloseUnderlyingWatcher())

	err = watcher.Run(context.Background())

	require.Error(t, err)
}

func TestFileWatcherStopsWhenItsWatcherIsClosed(t *testing.T) {
	seen := &changes{}
	watcher, cancel, errCh := runWatcher(t, t.TempDir(), seen.record)
	defer cancel()
	time.Sleep(50 * time.Millisecond)

	require.NoError(t, watcher.CloseUnderlyingWatcher())

	select {
	case err := <-errCh:
		require.ErrorContains(t, err, "file watcher stopped")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Run to exit after the watcher was closed")
	}
}

func TestFileWatcherSaysWhenItLostEvents(t *testing.T) {
	lost := make(chan error, 1)
	watcher, err := watch.NewFileWatcher(t.TempDir(), 10*time.Millisecond, (&changes{}).record, quietLog)
	require.NoError(t, err)
	watcher.OnLost(func(cause error) error {
		lost <- cause
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- watcher.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)

	overflow := errors.New("events overflowed")
	watcher.SendWatcherError(overflow)

	select {
	case cause := <-lost:
		require.ErrorIs(t, cause, overflow)
	case <-time.After(2 * time.Second):
		t.Fatal("the loss of events was not reported")
	}
}

func TestFileWatcherWatchesARootWhoseNameIsADot(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	seen := &changes{}
	watcher, err := watch.NewFileWatcher(".", 10*time.Millisecond, seen.record, quietLog)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- watcher.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a"), 0o644))

	require.Eventually(t, func() bool {
		seen.mu.Lock()
		defer seen.mu.Unlock()
		return len(seen.files) > 0
	}, 5*time.Second, 20*time.Millisecond, "a root named . was ignored")
}

func TestFileWatcherWatchesARootWhoseNameWouldBeIgnoredBelowIt(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".hidden", "bazel-ws")
	require.NoError(t, os.MkdirAll(root, 0o755))
	seen := &changes{}
	watcher, err := watch.NewFileWatcher(root, 10*time.Millisecond, seen.record, quietLog)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- watcher.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)

	file := filepath.Join(root, "a.go")
	require.NoError(t, os.WriteFile(file, []byte("package a"), 0o644))

	require.Eventually(t, func() bool { return seen.has(file) }, 5*time.Second, 20*time.Millisecond)
}
