package collector_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

var _ collectevidence.FindingsCollector = (*collector.BazelFindingsCollector)(nil)

func TestBazelFindingsCollector_NoReports_NamesTheToolsThatReportedNothing(t *testing.T) {
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelFindingsCollector(runner)

	run, err := c.CollectFindings(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.NoError(t, err)
	assert.Empty(t, run.Reports)
	assert.Empty(t, run.BuildWarning)
	assert.Equal(t, []string{"golangci-lint"}, run.Unreported,
		"a configured tool that produced no SARIF must be reported as having analyzed nothing, named as gavel.yaml names it")
}

func TestBazelFindingsCollector_ReturnsEachReportWithItsToolAndBytes(t *testing.T) {
	sarif := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}`)
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_golangci_lint_submission_aspect": {sarif}}}
	c := collector.NewBazelFindingsCollector(runner)

	run, err := c.CollectFindings(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.NoError(t, err)
	assert.Equal(t, []collectevidence.FindingsReport{{Source: "golangci-lint", Data: sarif}}, run.Reports)
	assert.Empty(t, run.BuildWarning)
}

func TestBazelFindingsCollector_NoAspectsForEmptySelection(t *testing.T) {
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelFindingsCollector(r)

	run, err := c.CollectFindings(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{}, nil)

	require.NoError(t, err)
	assert.Equal(t, collectevidence.FindingsRun{}, run)
}

func TestBazelFindingsCollector_RunnerError(t *testing.T) {
	r := &fakeAnalysisRunner{err: fmt.Errorf("bazel build failed")}
	c := collector.NewBazelFindingsCollector(r)

	_, err := c.CollectFindings(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "run analysis")
}

func TestBazelFindingsCollector_PropagatesBuildWarning(t *testing.T) {
	sarif := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}`)
	runner := &fakeAnalysisRunner{
		sarifFiles:   map[string][][]byte{"go_golangci_lint_submission_aspect": {sarif}},
		buildWarning: fmt.Errorf("bazel build had failures"),
	}
	c := collector.NewBazelFindingsCollector(runner)

	run, err := c.CollectFindings(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.NoError(t, err)
	assert.Len(t, run.Reports, 1)
	assert.Equal(t, "bazel build had failures", run.BuildWarning)
}

func writeModule(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "MODULE.bazel"), []byte(content), 0o644))
	return root
}

func TestBazelFindingsCollector_RulesRsConsumer_RunsTheVariantAspect(t *testing.T) {
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelFindingsCollector(runner)
	workspace := writeModule(t, `bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n")

	_, err := c.CollectFindings(context.Background(), workspace, []string{"//pkg:lib"}, map[string][]string{"rust": {"clippy"}}, nil)

	require.NoError(t, err)
	require.Len(t, runner.config.Aspects, 1)
	assert.Equal(t, "gavel_tools_rust_rs", runner.config.Aspects[0].Module,
		"judge must resolve the same variant init wired")
}

func TestBazelFindingsCollector_ConsumerWithoutRulesRs_RunsTheBaseAspect(t *testing.T) {
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelFindingsCollector(runner)
	workspace := writeModule(t, `bazel_dep(name = "rules_rust", version = "0.60.0")`+"\n")

	_, err := c.CollectFindings(context.Background(), workspace, []string{"//pkg:lib"}, map[string][]string{"rust": {"clippy"}}, nil)

	require.NoError(t, err)
	require.Len(t, runner.config.Aspects, 1)
	assert.Equal(t, "gavel_tools_rust", runner.config.Aspects[0].Module)
}

func workspaceWithAnUnreadableModule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "MODULE.bazel"), 0o755))
	return root
}

func TestBazelFindingsCollector_AModuleFileThatCannotBeReadStopsTheRunInsteadOfLookingUndeclared(t *testing.T) {
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelFindingsCollector(runner)

	_, err := c.CollectFindings(context.Background(), workspaceWithAnUnreadableModule(t), []string{"//pkg:lib"}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "module file")
	assert.Empty(t, runner.config.Workspace)
}

func TestBazelFindingsCollector_EachReportSaysWhichTargetsReportedIt(t *testing.T) {
	sarif := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}`)
	runner := &fakeAnalysisRunner{files: map[string][]runner.SARIFFile{"go_golangci_lint_submission_aspect": {{Name: "pkg/a.sarif", Data: sarif, Labels: []string{"//pkg:lib", "//pkg:lib_test"}}}}}
	c := collector.NewBazelFindingsCollector(runner)

	run, err := c.CollectFindings(context.Background(), t.TempDir(), []string{"//pkg/..."}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.NoError(t, err)
	assert.Equal(t, []collectevidence.FindingsReport{{Source: "golangci-lint", Data: sarif, Labels: []string{"//pkg:lib", "//pkg:lib_test"}}}, run.Reports)
}
