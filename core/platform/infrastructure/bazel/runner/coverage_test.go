package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveTestlogsDir_PrefersSymlink(t *testing.T) {
	dir := t.TempDir()
	testlogsDir := filepath.Join(dir, "bazel-testlogs")
	require.NoError(t, os.MkdirAll(testlogsDir, 0o755))

	got, err := resolveTestlogsDirWith(t.Context(), &fakeRunner{}, dir)

	require.NoError(t, err)
	assert.Equal(t, testlogsDir, got)
}

func TestResolveTestlogsDirWith_FallbackToBazelInfo(t *testing.T) {
	workspace := t.TempDir()
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("/some/output_base/execroot/project/bazel-out\n")},
	}}

	got, err := resolveTestlogsDirWith(t.Context(), fake, workspace)

	require.NoError(t, err)
	assert.Equal(t, "/some/output_base/execroot/project/testlogs", got)
}

func TestResolveTestlogsDirWith_BazelInfoError(t *testing.T) {
	workspace := t.TempDir()
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("fail"), Err: fmt.Errorf("info error")},
	}}

	_, err := resolveTestlogsDirWith(t.Context(), fake, workspace)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel info output_path")
}

func createCoverageFile(t *testing.T, testlogsDir, testPath, content string) {
	t.Helper()
	dir := filepath.Join(testlogsDir, testPath)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	if content != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "coverage.dat"), []byte(content), 0o644))
	} else {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "coverage.dat"), nil, 0o644))
	}
}
