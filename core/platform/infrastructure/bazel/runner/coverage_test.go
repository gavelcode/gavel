package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func remoteCoverageRun(t *testing.T, workspace string, fake *fakeRunner) (*runner.AnalysisResult, error) {
	t.Helper()
	stream := bepStream{dir: t.TempDir(), testResults: []testResultSpec{{label: "//app:app_test", run: 1, shard: 1, attempt: 1, remote: true}}}
	hook := stream.hook(t)
	fake.runHook = func(dir string, args []string) {
		if slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "--build_event_json_file=") }) {
			hook(dir, args)
		}
	}
	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})
	if err != nil {
		return nil, fmt.Errorf("run the coverage analysis: %w", err)
	}
	return result, nil
}

func TestRemoteCoverage_ReadsTheTestlogsOfTheWorkspaceSymlinkWithoutAskingBazel(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:a.go\nend_of_record\n")
	fake := &fakeRunner{results: []fakeResult{{}}}

	result, err := remoteCoverageRun(t, workspace, fake)

	require.NoError(t, err)
	assert.Equal(t, "SF:a.go\nend_of_record\n", string(result.CoverageData))
	assert.Len(t, fake.calls, 1)
}

func TestRemoteCoverage_WithoutTheSymlinkAsksBazelWhereTheTestlogsAre(t *testing.T) {
	workspace := t.TempDir()
	base := t.TempDir()
	createCoverageFile(t, filepath.Join(base, "execroot", "project", "testlogs"), "app/app_test", "SF:b.go\nend_of_record\n")
	fake := &fakeRunner{results: []fakeResult{
		{},
		{Stdout: []byte(filepath.Join(base, "execroot", "project", "bazel-out") + "\n")},
	}}

	result, err := remoteCoverageRun(t, workspace, fake)

	require.NoError(t, err)
	assert.Equal(t, "SF:b.go\nend_of_record\n", string(result.CoverageData))
	require.Len(t, fake.calls, 2)
	assert.Equal(t, []string{"info", "output_path"}, fake.calls[1].Args[:2])
	assertPlainText(t, fake.calls[1].Args)
}

func TestRemoteCoverage_WhenBazelCannotSayWhereTheTestlogsAreTheCoverageWarnsAndSaysSo(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{},
		{Stderr: []byte("fail"), Err: fmt.Errorf("info error")},
	}}

	result, err := remoteCoverageRun(t, t.TempDir(), fake)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
	assert.Contains(t, result.CoverageWarning.Error(), "bazel info output_path")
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
	stream := bepStream{dir: t.TempDir(), testLCOV: []string{path}, testLabels: []string{label}}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}
	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})
	require.NoError(t, err)
	return string(result.CoverageData)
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
