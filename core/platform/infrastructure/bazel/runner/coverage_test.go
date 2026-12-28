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

func mergeOne(t *testing.T, workspace, label, report string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "coverage.dat")
	require.NoError(t, os.WriteFile(path, []byte(report), 0o644))
	data, _, err := mergeReportedCoverage(t.Context(), &fakeRunner{}, workspace, []reportedTest{{label: label, uri: "file://" + path}})
	require.NoError(t, err)
	return string(data)
}

func touch(t *testing.T, workspace string, files ...string) {
	t.Helper()
	for _, file := range files {
		path := filepath.Join(workspace, filepath.FromSlash(file))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	}
}

func TestMergeReportedCoverage_AReportNamedFromItsPackageIsNamedFromTheWorkspace(t *testing.T) {
	workspace := t.TempDir()
	touch(t, workspace, "apps/web/src/app/App.tsx", "apps/web/src/main.ts")

	got := mergeOne(t, workspace, "//apps/web:web_test", "SF:src/app/App.tsx\nDA:1,1\nend_of_record\nSF:src/main.ts\nDA:1,0\nend_of_record\n")

	assert.Equal(t, "SF:apps/web/src/app/App.tsx\nDA:1,1\nend_of_record\nSF:apps/web/src/main.ts\nDA:1,0\nend_of_record\n", got)
}

func TestMergeReportedCoverage_TheLabelOfAnotherSpellingOfTheMainRepositoryIsTheSame(t *testing.T) {
	for _, label := range []string{"@@//apps/web:web_test", "@//apps/web:web_test"} {
		workspace := t.TempDir()
		touch(t, workspace, "apps/web/src/a.ts")

		got := mergeOne(t, workspace, label, "SF:src/a.ts\nend_of_record\n")

		assert.Equal(t, "SF:apps/web/src/a.ts\nend_of_record\n", got, label)
	}
}

func TestMergeReportedCoverage_OneBaseForTheWholeReportEvenWhenAFileExistsInBothPlaces(t *testing.T) {
	workspace := t.TempDir()
	touch(t, workspace, "src/main.ts", "apps/web/src/main.ts", "apps/web/src/a.ts", "apps/web/src/b.ts")

	got := mergeOne(t, workspace, "//apps/web:web_test", "SF:src/main.ts\nend_of_record\nSF:src/a.ts\nend_of_record\nSF:src/b.ts\nend_of_record\n")

	assert.Equal(t, "SF:apps/web/src/main.ts\nend_of_record\nSF:apps/web/src/a.ts\nend_of_record\nSF:apps/web/src/b.ts\nend_of_record\n", got)
}

func TestMergeReportedCoverage_AReportNamedFromTheWorkspaceIsNotTouched(t *testing.T) {
	workspace := t.TempDir()
	touch(t, workspace, "core/platform/a.go", "core/platform/b.go", "core/platform/core/platform/a.go")
	report := "TN:\nSF:core/platform/a.go\nFN:3,F\nDA:3,1\nend_of_record\nSF:core/platform/b.go\nDA:4,0\nend_of_record\n"

	got := mergeOne(t, workspace, "//core/platform:shared_test", report)

	assert.Equal(t, report, got)
}

func TestMergeReportedCoverage_TheRootPackageChangesNothing(t *testing.T) {
	workspace := t.TempDir()
	touch(t, workspace, "src/a.ts")
	report := "SF:src/a.ts\nend_of_record\n"

	assert.Equal(t, report, mergeOne(t, workspace, "//:root_test", report))
}

func TestMergeReportedCoverage_ATestOfAnotherRepositoryChangesNothing(t *testing.T) {
	workspace := t.TempDir()
	touch(t, workspace, "apps/web/src/a.ts")
	report := "SF:src/a.ts\nend_of_record\n"

	assert.Equal(t, report, mergeOne(t, workspace, "@dep//apps/web:web_test", report))
}

func TestMergeReportedCoverage_AFileThatExistsInNeitherPlaceStaysAsItIs(t *testing.T) {
	workspace := t.TempDir()
	touch(t, workspace, "apps/web/src/a.ts")

	got := mergeOne(t, workspace, "//apps/web:web_test", "SF:src/a.ts\nend_of_record\nSF:src/gone.ts\nend_of_record\n")

	assert.Equal(t, "SF:apps/web/src/a.ts\nend_of_record\nSF:src/gone.ts\nend_of_record\n", got)
}

func TestMergeReportedCoverage_AReportWithNoFileInEitherPlaceStaysAsItIs(t *testing.T) {
	report := "SF:src/gone.ts\nend_of_record\n"

	assert.Equal(t, report, mergeOne(t, t.TempDir(), "//apps/web:web_test", report))
}
