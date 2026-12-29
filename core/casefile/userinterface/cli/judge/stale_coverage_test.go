package judge_test

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

func fakeBazelExiting(code string) string {
	return strings.ReplaceAll(fakeBazelNoTests, "exit 4", "exit "+code)
}

const fakeBazelNoTests = `#!/bin/sh
for arg in "$@"; do
  case "$arg" in
    --build_event_json_file=*) : > "${arg#--build_event_json_file=}" ;;
  esac
done
exit 4
`

func TestRun_CoverageLeftByEarlierRunsDoesNotSatisfyTheCoverageRuleWhenNoTestRan(t *testing.T) {
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	stale := filepath.Join(workspace, "bazel-testlogs", "apps", "web", "web_test")
	require.NoError(t, os.MkdirAll(stale, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(stale, "coverage.dat"), []byte("SF:apps/web/a.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n"), 0o644))
	binDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "bazel"), []byte(fakeBazelNoTests), 0o755))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: nil}
	proj := projectWithCoverageRule(t)
	finder.projects = append(finder.projects, proj)
	dependencies := newRunDeps(t, finder)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	bazel := collector.NewBatchRunner(collector.NewBazelRunner(runner.NewBazel(runner.NewExecRunner(slog.New(slog.NewTextHandler(io.Discard, nil))), slog.New(slog.NewTextHandler(io.Discard, nil)))))
	dependencies.collectEvH = collectevidence.NewHandler(
		stubFindingsCollector{}, collector.NewBazelCoverageCollector(bazel), nil,
		testFindingsHandler(), testCoverageHandler(), nil,
		collectevidence.WithBatcher(bazel),
	)
	cmd, args := commandFor(dependencies, []string{"--absolute", "--no-baseline-update"})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)

	err := cmd.Execute()

	require.ErrorIs(t, err, judge.ErrVerdictFail)
	assert.Contains(t, buf.String(), "coverage was not measured: no tests found")
}

func TestRun_ACoverageRunThatFailedToBuildStillGivesAVerdictWithItsReasons(t *testing.T) {
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	binDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "bazel"), []byte(fakeBazelExiting("1")), 0o755))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{projectWithCoverageRule(t)}}
	dependencies := newRunDeps(t, finder)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	bazel := collector.NewBatchRunner(collector.NewBazelRunner(runner.NewBazel(runner.NewExecRunner(slog.New(slog.NewTextHandler(io.Discard, nil))), slog.New(slog.NewTextHandler(io.Discard, nil)))))
	dependencies.collectEvH = collectevidence.NewHandler(
		stubFindingsCollector{}, collector.NewBazelCoverageCollector(bazel), nil,
		testFindingsHandler(), testCoverageHandler(), nil,
		collectevidence.WithBatcher(bazel),
	)
	cmd, args := commandFor(dependencies, []string{"--absolute", "--no-baseline-update"})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)

	err := cmd.Execute()

	require.ErrorIs(t, err, judge.ErrVerdictFail)
	assert.Contains(t, buf.String(), "VERDICT: FAIL")
	assert.Contains(t, buf.String(), "coverage was not measured")
	assert.Contains(t, buf.String(), "tests could not be fully run")
}
