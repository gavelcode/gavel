package workspacefolders_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/workspacefolders"
)

func writeFile(t *testing.T, root, relative string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
}

func collect(walk *workspacefolders.Walk) []string {
	var folders []string
	for folder := range walk.Folders() {
		folders = append(folders, folder)
	}
	return folders
}

func TestFolders_ListsTheFoldersThatDirectlyHoldAFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "BUILD.bazel")
	writeFile(t, root, "internal/domain/order/order.go")
	writeFile(t, root, "internal/application/use.go")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "empty/nested"), 0o755))

	walk := workspacefolders.In(root)
	folders := collect(walk)

	require.NoError(t, walk.Err())
	assert.Equal(t, []string{".", "internal/application", "internal/domain/order"}, folders)
}

func TestFolders_DoesNotEnterGitNorNodeModules(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".git/objects/pack/x")
	writeFile(t, root, "node_modules/lib/index.js")
	writeFile(t, root, "web/node_modules/lib/index.js")
	writeFile(t, root, "web/src/app.ts")

	walk := workspacefolders.In(root)

	assert.Equal(t, []string{"web/src"}, collect(walk))
	require.NoError(t, walk.Err())
}

func TestFolders_DoesNotFollowSymbolicLinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, outside, "secret/file.txt")
	writeFile(t, root, "real/file.go")
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "linked")))
	require.NoError(t, os.Symlink(filepath.Join(root, "real", "file.go"), filepath.Join(root, "alias.go")))

	walk := workspacefolders.In(root)

	assert.Equal(t, []string{"real"}, collect(walk))
	require.NoError(t, walk.Err())
}

func TestFolders_StopsWhenTheConsumerStops(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a/file.go")
	writeFile(t, root, "b/file.go")
	blocked := filepath.Join(root, "c")
	require.NoError(t, os.MkdirAll(blocked, 0o755))
	writeFile(t, root, "c/inner/file.go")
	require.NoError(t, os.Chmod(blocked, 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

	walk := workspacefolders.In(root)
	var first string
	for folder := range walk.Folders() {
		first = folder
		break
	}

	assert.Equal(t, "a", first)
	require.NoError(t, walk.Err())
}

func TestErr_ReportsAFolderThatCannotBeRead(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a/file.go")
	blocked := filepath.Join(root, "b")
	require.NoError(t, os.MkdirAll(blocked, 0o755))
	require.NoError(t, os.Chmod(blocked, 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

	walk := workspacefolders.In(root)
	folders := collect(walk)

	assert.Equal(t, []string{"a"}, folders)
	require.Error(t, walk.Err())
	assert.Contains(t, walk.Err().Error(), "b")
}

func TestErr_ReportsAWorkspaceThatDoesNotExist(t *testing.T) {
	walk := workspacefolders.In(filepath.Join(t.TempDir(), "missing"))

	assert.Empty(t, collect(walk))
	require.Error(t, walk.Err())
}

func TestErr_IsNilBeforeIterating(t *testing.T) {
	assert.NoError(t, workspacefolders.In(t.TempDir()).Err())
}
