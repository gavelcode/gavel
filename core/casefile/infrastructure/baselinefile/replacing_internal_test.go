package baselinefile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errLocked = errors.New("this file is locked")

func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	held := make(map[string]string, len(entries))
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, err)
		held[entry.Name()] = string(content)
	}
	return held
}

func folderWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	return dir
}

func lockedAt(locked string) func(from, to string) error {
	return func(from, to string) error {
		if filepath.Base(to) == locked {
			return errLocked
		}
		return os.Rename(from, to)
	}
}

func TestWhenOneFileCannotBeReplacedNoneChangesWhicheverItIs(t *testing.T) {
	all := map[string]string{"findings": "old\n", "architecture": "old-arch\n", "coverage": "50\n", "coverage.json": "{}"}
	held := map[string]map[string]string{
		"every file was there":   all,
		"only findings and arch": {"findings": "old\n", "architecture": "old-arch\n"},
		"none was there":         {},
	}
	planned := []plannedFile{
		writtenFile("findings", nil),
		writtenFile("architecture", []byte("new-arch\n")),
		writtenFile("coverage", []byte("90\n")),
		writtenFile("coverage.json", []byte(`{"percent":90}`)),
	}
	for name, files := range held {
		for _, locked := range []string{"findings", "architecture", "coverage", "coverage.json"} {
			t.Run(name+", "+locked+" is locked", func(t *testing.T) {
				dir := folderWith(t, files)

				err := replaceFiles(dir, planned, lockedAt(locked))

				require.ErrorIs(t, err, errLocked)
				require.ErrorContains(t, err, filepath.Join(dir, locked))
				assert.Equal(t, files, filesIn(t, dir))
			})
		}
	}
}

func TestAFileThatWasTakenAwayComesBackWhenALaterOneCannotBeReplaced(t *testing.T) {
	files := map[string]string{"findings": "old\n", "architecture": "old-arch\n", "coverage": "50\n"}
	dir := folderWith(t, files)
	planned := []plannedFile{absentFile("findings"), absentFile("architecture"), writtenFile("coverage", []byte("90\n"))}

	err := replaceFiles(dir, planned, lockedAt("coverage"))

	require.ErrorIs(t, err, errLocked)
	assert.Equal(t, files, filesIn(t, dir))
}

func TestWhenEveryFileCanBeReplacedNothingElseIsLeftInTheFolder(t *testing.T) {
	dir := folderWith(t, map[string]string{"findings": "old\n", "architecture": "old-arch\n"})
	planned := []plannedFile{writtenFile("findings", []byte("new\n")), absentFile("architecture"), writtenFile("coverage", []byte("90\n"))}

	require.NoError(t, replaceFiles(dir, planned, os.Rename))

	assert.Equal(t, map[string]string{"findings": "new\n", "coverage": "90\n"}, filesIn(t, dir))
}

func TestAFileThatCannotBeReadStopsBeforeAnyChange(t *testing.T) {
	files := map[string]string{"findings": "old\n", "architecture": "old-arch\n"}
	dir := folderWith(t, files)
	unreadable := filepath.Join(dir, "architecture")
	require.NoError(t, os.Chmod(unreadable, 0o000))

	err := replaceFiles(dir, []plannedFile{writtenFile("findings", nil), writtenFile("architecture", nil)}, os.Rename)

	require.ErrorIs(t, err, os.ErrPermission)
	require.NoError(t, os.Chmod(unreadable, 0o644))
	assert.Equal(t, files, filesIn(t, dir))
}
