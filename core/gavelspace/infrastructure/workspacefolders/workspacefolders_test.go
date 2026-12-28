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

func TestFolders_GoesOnPastAFolderThatCannotBeRead(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a/inner/file.go")
	writeFile(t, root, "b/file.go")
	blocked := filepath.Join(root, "a")
	require.NoError(t, os.Chmod(blocked, 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

	walk := workspacefolders.In(root)
	folders := collect(walk)

	assert.Equal(t, []string{"b"}, folders)
	require.Error(t, walk.Err())
	assert.Contains(t, walk.Err().Error(), "a")
}

func TestFolders_KeepsTheFirstErrorOfSeveralUnreadableFolders(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a/inner/file.go")
	writeFile(t, root, "b/inner/file.go")
	for _, name := range []string{"a", "b"} {
		blocked := filepath.Join(root, name)
		require.NoError(t, os.Chmod(blocked, 0o000))
		t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })
	}

	walk := workspacefolders.In(root)
	collect(walk)

	require.Error(t, walk.Err())
	assert.Contains(t, walk.Err().Error(), `"a"`)
	assert.NotContains(t, walk.Err().Error(), `"b"`)
}

func TestFolders_ADisappearedFolderIsNotAnError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "file.go")
	writeFile(t, root, "gone/file.go")
	writeFile(t, root, "kept/file.go")

	walk := workspacefolders.In(root)
	var folders []string
	for folder := range walk.Folders() {
		folders = append(folders, folder)
		if folder == "." {
			require.NoError(t, os.RemoveAll(filepath.Join(root, "gone")))
		}
	}

	assert.Equal(t, []string{".", "kept"}, folders)
	require.NoError(t, walk.Err())
}

func TestFolders_AFolderReachedThroughALinkIsAlsoGivenByThePathOfTheLink(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "libs/domain/order.go")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "internal"), 0o755))
	require.NoError(t, os.Symlink("../libs/domain", filepath.Join(root, "internal", "domain")))

	walk := workspacefolders.In(root)
	folders := collect(walk)

	require.NoError(t, walk.Err())
	assert.Equal(t, []string{"libs/domain", "internal/domain"}, folders)
}

func TestFolders_FollowsALinkIntoAFolderTheWalkSkipsAndGivesThePathOfTheLink(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "node_modules/pkg/index.js")
	require.NoError(t, os.Symlink(filepath.Join(root, "node_modules", "pkg"), filepath.Join(root, "vendor")))

	walk := workspacefolders.In(root)
	folders := collect(walk)

	require.NoError(t, walk.Err())
	assert.Equal(t, []string{"vendor"}, folders)
}

func TestFolders_FollowsARelativeLinkAndGivesTheFoldersBelowItByTheLinkPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "node_modules/pkg/lib/index.js")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "libs"), 0o755))
	require.NoError(t, os.Symlink("../node_modules/pkg", filepath.Join(root, "libs", "pkg")))

	walk := workspacefolders.In(root)
	folders := collect(walk)

	require.NoError(t, walk.Err())
	assert.Equal(t, []string{"libs/pkg/lib"}, folders)
}

func TestFolders_ALinkLoopEnds(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a/file.go")
	require.NoError(t, os.Symlink(root, filepath.Join(root, "a", "back")))
	require.NoError(t, os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "again")))

	walk := workspacefolders.In(root)
	folders := collect(walk)

	require.NoError(t, walk.Err())
	assert.Equal(t, []string{"a", "a/back/a", "again"}, folders)
}

func TestFolders_DoesNotFollowALinkThatLeavesTheWorkspace(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, outside, "out/file.go")
	writeFile(t, root, "src/file.go")
	require.NoError(t, os.Symlink(filepath.Join(outside, "out"), filepath.Join(root, "bazel-out")))
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "src", "up")))

	walk := workspacefolders.In(root)

	assert.Equal(t, []string{"src"}, collect(walk))
	require.NoError(t, walk.Err())
}

func TestFolders_ABrokenLinkIsNotAnError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "src/file.go")
	require.NoError(t, os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "dangling")))

	walk := workspacefolders.In(root)

	assert.Equal(t, []string{"src"}, collect(walk))
	require.NoError(t, walk.Err())
}

func TestSourceWalksTheWorkspaceItIsGiven(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a/file.go")

	walk := workspacefolders.NewSource().Walk(root)
	var folders []string
	for folder := range walk.Folders() {
		folders = append(folders, folder)
	}

	assert.Equal(t, []string{"a"}, folders)
	require.NoError(t, walk.Err())
}

func TestFolders_TwoLinksToTheSameFolderAreBothFolders(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "libs/shared/shared.go")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "orders"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "payments"), 0o755))
	require.NoError(t, os.Symlink("../libs/shared", filepath.Join(root, "orders", "shared")))
	require.NoError(t, os.Symlink("../libs/shared", filepath.Join(root, "payments", "shared")))

	folders := collect(workspacefolders.In(root))

	assert.Equal(t, []string{"libs/shared", "orders/shared", "payments/shared"}, folders)
}
