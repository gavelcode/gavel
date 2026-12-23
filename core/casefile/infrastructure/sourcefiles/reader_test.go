package sourcefiles_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcefiles"
)

func workspaceWith(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	workspace := filepath.Join(base, "ws")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "pkg", "a.go"), []byte("package a"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(base, "outside.txt"), []byte("secret"), 0o600))
	return base, workspace
}

func TestReader_ReadsAFileRelativeToTheWorkspace(t *testing.T) {
	_, workspace := workspaceWith(t)

	content, err := sourcefiles.NewReader().ReadSource(workspace, "pkg/a.go")

	require.NoError(t, err)
	assert.Equal(t, "package a", string(content))
}

func TestReader_FailsWhenTheFileDoesNotExist(t *testing.T) {
	_, workspace := workspaceWith(t)

	_, err := sourcefiles.NewReader().ReadSource(workspace, "gone.go")

	require.Error(t, err)
}

func TestReader_RefusesAPathThatLeavesTheWorkspace(t *testing.T) {
	_, workspace := workspaceWith(t)

	_, err := sourcefiles.NewReader().ReadSource(workspace, "../outside.txt")

	require.Error(t, err)
}

func TestReader_RefusesAnAbsolutePath(t *testing.T) {
	base, workspace := workspaceWith(t)

	_, err := sourcefiles.NewReader().ReadSource(workspace, filepath.Join(base, "outside.txt"))

	require.Error(t, err)
}

func TestReader_RefusesASymlinkToAFileOutsideTheWorkspace(t *testing.T) {
	base, workspace := workspaceWith(t)
	require.NoError(t, os.Symlink(filepath.Join(base, "outside.txt"), filepath.Join(workspace, "link.txt")))

	_, err := sourcefiles.NewReader().ReadSource(workspace, "link.txt")

	require.Error(t, err)
}

func TestReader_RefusesADirectory(t *testing.T) {
	_, workspace := workspaceWith(t)

	_, err := sourcefiles.NewReader().ReadSource(workspace, "pkg")

	require.Error(t, err)
}

func TestReader_FollowsASymlinkThatStaysInsideTheWorkspace(t *testing.T) {
	_, workspace := workspaceWith(t)
	require.NoError(t, os.Symlink("pkg/a.go", filepath.Join(workspace, "alias.go")))

	content, err := sourcefiles.NewReader().ReadSource(workspace, "alias.go")

	require.NoError(t, err)
	assert.Equal(t, "package a", string(content))
}
