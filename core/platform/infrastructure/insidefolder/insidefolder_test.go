package insidefolder_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/insidefolder"
)

func folders(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "work", ".gavel", "baseline")
	outside = filepath.Join(base, "outside")
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.MkdirAll(outside, 0o755))
	return root, outside
}

func TestCheckAcceptsAFolderThatIsInsideTheRoot(t *testing.T) {
	root, _ := folders(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "team", "app"), 0o755))

	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "team", "app")))
	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "not", "there", "yet")))
}

func TestCheckAcceptsARootThatDoesNotExistYet(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, ".gavel", "baseline")

	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "app")))
}

func TestCheckAcceptsARootThatIsItselfALink(t *testing.T) {
	root, outside := folders(t)
	moved := filepath.Join(outside, "real-baseline")
	require.NoError(t, os.MkdirAll(moved, 0o755))
	require.NoError(t, os.RemoveAll(root))
	require.NoError(t, os.Symlink(moved, root))

	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "app")))
	require.NoError(t, os.MkdirAll(filepath.Join(moved, "team"), 0o755))
	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "team", "app")))
}

func TestCheckAcceptsAParentOfTheRootThatIsALink(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real-gavel", "baseline")
	require.NoError(t, os.MkdirAll(real, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(base, "work"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(base, "real-gavel"), filepath.Join(base, "work", ".gavel")))
	root := filepath.Join(base, "work", ".gavel", "baseline")

	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "app")))
}

func TestCheckRefusesAFolderThatIsALinkToOutsideAndNamesTheLink(t *testing.T) {
	root, outside := folders(t)
	link := filepath.Join(root, "app")
	require.NoError(t, os.Symlink(outside, link))

	err := insidefolder.Check(root, link)

	require.Error(t, err)
	assert.Contains(t, err.Error(), link)
	assert.Contains(t, err.Error(), outside)
}

func TestCheckRefusesAFolderThatCrossesALinkToOutside(t *testing.T) {
	root, outside := folders(t)
	link := filepath.Join(root, "up")
	require.NoError(t, os.Symlink("../../..", link))

	err := insidefolder.Check(root, filepath.Join(root, "up", "x"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), link)
	_ = outside
}

func TestCheckRefusesALinkThroughAnotherLinkThatEndsOutside(t *testing.T) {
	root, outside := folders(t)
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "first")))
	require.NoError(t, os.Symlink(filepath.Join(root, "first"), filepath.Join(root, "second")))

	assert.Error(t, insidefolder.Check(root, filepath.Join(root, "second")))
}

func TestCheckAcceptsALinkThatStaysInsideTheRoot(t *testing.T) {
	root, _ := folders(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "real"), 0o755))
	require.NoError(t, os.Symlink("real", filepath.Join(root, "alias")))

	assert.NoError(t, insidefolder.Check(root, filepath.Join(root, "alias")))
}
