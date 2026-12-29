package sarif_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

func TestFileSourceReaderReadsLine(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.go"), []byte("package main\n\n  func Foo() {\n}\n"), 0644))

	reader := sarif.NewFileSourceReader(dir)
	content, err := reader.ReadLine("file.go", 3)

	require.NoError(t, err)
	assert.Equal(t, "func Foo() {", content, "must strip leading/trailing whitespace")
}

func TestFileSourceReaderRejectsNonPositiveLine(t *testing.T) {
	reader := sarif.NewFileSourceReader(t.TempDir())

	_, err := reader.ReadLine("file.go", 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "line must be positive")

	_, err = reader.ReadLine("file.go", -1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "line must be positive")
}

func TestFileSourceReaderReturnsErrorForMissingFile(t *testing.T) {
	reader := sarif.NewFileSourceReader(t.TempDir())

	_, err := reader.ReadLine("nonexistent.go", 1)

	require.Error(t, err)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestFileSourceReaderReadsALineLongerThanAnyBufferAndTheOnesAfterIt(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("x", 300_000)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "min.js"), []byte("first\n"+long+"\nthird\n"+long+"  \n"), 0o644))
	reader := sarif.NewFileSourceReader(dir)

	second, err := reader.ReadLine("min.js", 2)
	require.NoError(t, err)
	third, err := reader.ReadLine("min.js", 3)
	require.NoError(t, err)
	fourth, err := reader.ReadLine("min.js", 4)
	require.NoError(t, err)

	assert.Equal(t, long, second)
	assert.Equal(t, "third", third)
	assert.Equal(t, long, fourth)
}

func TestFileSourceReaderReadsTheLastLineWithoutANewline(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.go"), []byte("a\nb"), 0o644))

	content, err := sarif.NewFileSourceReader(dir).ReadLine("file.go", 2)

	require.NoError(t, err)
	assert.Equal(t, "b", content)
}

func TestFileSourceReaderSaysThereIsNoSuchLineBeyondTheEnd(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.go"), []byte("a\nb\n"), 0o644))
	reader := sarif.NewFileSourceReader(dir)

	_, err := reader.ReadLine("file.go", 3)
	require.ErrorIs(t, err, sarif.ErrNoSuchLine)
	_, err = reader.ReadLine("file.go", 0)
	require.ErrorIs(t, err, sarif.ErrNoSuchLine)
}

func TestFileSourceReaderDoesNotCallAFileItCannotReadMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.go")
	require.NoError(t, os.WriteFile(path, []byte("a\n"), 0o644))
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(path, 0o644)) })

	_, err := sarif.NewFileSourceReader(dir).ReadLine("secret.go", 1)

	require.ErrorIs(t, err, fs.ErrPermission)
}

func TestFileSourceReaderOutOfRange(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.go"), []byte("line1\nline2\n"), 0644))

	reader := sarif.NewFileSourceReader(dir)
	_, err := reader.ReadLine("file.go", 99)

	require.Error(t, err)
}

func TestFileSourceReaderFollowsALinkThatStaysInsideTheWorkspace(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "real"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "real", "a.go"), []byte("one\ntwo\n"), 0o644))
	require.NoError(t, os.Symlink(filepath.Join("real", "a.go"), filepath.Join(dir, "link.go")))

	content, err := sarif.NewFileSourceReader(dir).ReadLine("link.go", 2)

	require.NoError(t, err)
	assert.Equal(t, "two", content)
}

func TestFileSourceReaderTreatsWhatLeavesTheWorkspaceAsNotAFileOfIt(t *testing.T) {
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret\n"), 0o644))
	dir := t.TempDir()
	workspace := filepath.Join(dir, "ws")
	require.NoError(t, os.MkdirAll(workspace, 0o755))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(workspace, "link.txt")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sibling.txt"), []byte("sibling\n"), 0o644))
	reader := sarif.NewFileSourceReader(workspace)

	for name, path := range map[string]string{
		"a link that leaves": "link.txt",
		"dot dot":            "../sibling.txt",
		"absolute":           filepath.Join(outside, "secret.txt"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := reader.ReadLine(path, 1)

			require.ErrorIs(t, err, fs.ErrNotExist)
		})
	}
}

func TestFileSourceReaderTreatsWhatIsNotARegularFileAsNotAFileOfTheWorkspace(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder"), 0o755))
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644))
	reader := sarif.NewFileSourceReader(dir)

	for _, path := range []string{"folder", "pipe"} {
		_, err := reader.ReadLine(path, 1)

		require.ErrorIs(t, err, fs.ErrNotExist, path)
	}
}

func TestFileSourceReaderKeepsTheFirstMebibyteOfAVeryLongLineAndFindsTheOnesBelow(t *testing.T) {
	dir := t.TempDir()
	medium := strings.Repeat("m", 70_000)
	huge := strings.Repeat("h", 3<<20)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gen.js"), []byte(medium+"\n"+huge+"\nthe finding\n"), 0o644))
	reader := sarif.NewFileSourceReader(dir)

	first, err := reader.ReadLine("gen.js", 1)
	require.NoError(t, err)
	second, err := reader.ReadLine("gen.js", 2)
	require.NoError(t, err)
	again, err := reader.ReadLine("gen.js", 2)
	require.NoError(t, err)
	below, err := reader.ReadLine("gen.js", 3)
	require.NoError(t, err)

	assert.Equal(t, medium, first, "up to 64 KB and beyond the line is whole")
	assert.Equal(t, huge[:1<<20], second)
	assert.Equal(t, second, again)
	assert.Equal(t, "the finding", below)
}
