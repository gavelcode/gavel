package sourcefiles_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcefiles"
)

func TestReader_ReadsAFileRelativeToTheWorkspace(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "pkg", "a.go"), []byte("package a"), 0o600))

	content, err := sourcefiles.NewReader().ReadSource(workspace, "pkg/a.go")

	require.NoError(t, err)
	assert.Equal(t, "package a", string(content))
}

func TestReader_FailsWhenTheFileDoesNotExist(t *testing.T) {
	_, err := sourcefiles.NewReader().ReadSource(t.TempDir(), "gone.go")

	require.Error(t, err)
}
