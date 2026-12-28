package sarif_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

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
