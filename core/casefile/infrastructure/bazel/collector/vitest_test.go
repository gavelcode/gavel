package collector_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
)

func TestVitestCollectorEmptyTargets(t *testing.T) {
	c := collector.NewVitestCoverageCollector(slog.Default())

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), nil, nil, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Nil(t, res.Data)
}

func fakeNpx(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "npx"), []byte("#!/bin/sh\n"+script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func vitestProject(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "package.json"), []byte(`{"devDependencies":{"vitest":"5"}}`), 0o644))
	return workspace
}

const failingVitest = `for a in "$@"; do
  case "$a" in
    --outputFile.json=*) printf '{"success":false,"numFailedTests":2,"numFailedTestSuites":0,"numTotalTests":3,"numTotalTestSuites":1}' > "${a#--outputFile.json=}";;
    --coverage.reportsDirectory=*) d="${a#--coverage.reportsDirectory=}"; mkdir -p "$d"; printf 'SF:a.ts\nDA:1,1\nend_of_record\n' > "$d/lcov.info";;
  esac
done
echo "FAIL a.test.ts" >&2
exit 1
`

func TestVitestCollectorReportsFailedTestsWithTheirCoverage(t *testing.T) {
	fakeNpx(t, failingVitest)
	c := collector.NewVitestCoverageCollector(slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := c.CollectCoverage(context.Background(), vitestProject(t), []string{"//..."}, nil, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.TestsFailed, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, res.Warning)
	assert.Contains(t, string(res.Data), "SF:a.ts")
}

func TestVitestCollectorReportsAnIncompleteRun(t *testing.T) {
	fakeNpx(t, "exit 137\n")
	c := collector.NewVitestCoverageCollector(slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := c.CollectCoverage(context.Background(), vitestProject(t), []string{"//..."}, nil, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.TestsIncomplete, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningPartial, res.Warning)
}

func TestVitestCollectorLeavesAProjectWithoutVitestAlone(t *testing.T) {
	fakeNpx(t, "echo should not run >&2\nexit 1\n")
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "package.json"), []byte(`{}`), 0o644))
	c := collector.NewVitestCoverageCollector(slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := c.CollectCoverage(context.Background(), workspace, []string{"//..."}, nil, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageResult{}, res)
}

const vitestOfASubfolder = `for a in "$@"; do
  case "$a" in
    --outputFile.json=*) printf '{"success":true,"numFailedTests":0,"numFailedTestSuites":0,"numTotalTests":3,"numTotalTestSuites":1}' > "${a#--outputFile.json=}";;
    --coverage.reportsDirectory=*) d="${a#--coverage.reportsDirectory=}"; mkdir -p "$d"; printf 'SF:src/app.tsx\nDA:1,1\nend_of_record\n' > "$d/lcov.info";;
  esac
done
`

func TestVitestCollectorNamesTheFilesOfAProjectInASubfolderFromTheWorkspace(t *testing.T) {
	fakeNpx(t, vitestOfASubfolder)
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "apps", "web"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "apps", "web", "package.json"), []byte(`{"devDependencies":{"vitest":"5"}}`), 0o644))
	c := collector.NewVitestCoverageCollector(slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := c.CollectCoverage(context.Background(), workspace, []string{"//apps/web/..."}, nil, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, "SF:apps/web/src/app.tsx\nDA:1,1\nend_of_record\n", string(res.Data))
}
