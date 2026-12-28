package workspacefiles_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/infrastructure/workspacefiles"
)

var _ judgeworkspace.WorkspaceFiles = workspacefiles.Disk{}

func TestKindOfTellsAFileFromADirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.go")
	require.NoError(t, os.WriteFile(file, []byte("package a\n"), 0o600))

	fileKind, err := workspacefiles.Disk{}.KindOf(file)
	require.NoError(t, err)
	dirKind, err := workspacefiles.Disk{}.KindOf(dir)
	require.NoError(t, err)

	assert.Equal(t, judgeworkspace.KindFile, fileKind)
	assert.Equal(t, judgeworkspace.KindDirectory, dirKind)
}

func TestKindOfAMissingFileSaysItDoesNotExist(t *testing.T) {
	_, err := workspacefiles.Disk{}.KindOf(filepath.Join(t.TempDir(), "missing.go"))

	require.Error(t, err)
	assert.True(t, errors.Is(err, fs.ErrNotExist))
}

func TestResolveLinksFollowsASymlinkToTheRealPlace(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(real, link))

	resolved, err := workspacefiles.Disk{}.ResolveLinks(link)
	require.NoError(t, err)
	expected, err := filepath.EvalSymlinks(real)
	require.NoError(t, err)

	assert.Equal(t, expected, resolved)
}

func TestResolveLinksOfAMissingPathFails(t *testing.T) {
	_, err := workspacefiles.Disk{}.ResolveLinks(filepath.Join(t.TempDir(), "missing"))

	require.Error(t, err)
}
