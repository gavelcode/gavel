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

var _ collectevidence.ArchitectureCollector = (*collector.BazelArchitectureCollector)(nil)

func TestBazelArchitectureCollector_AspectsThatReportedNothingReturnNoEvidence(t *testing.T) {
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelArchitectureCollector(runner)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Empty(t, found, "nothing was evaluated, so nothing may be recorded as clean")
	assert.Empty(t, run.SARIFDocs)
	assert.Equal(t, []string{"archtest (go)"}, run.Unreported)
}

func TestBazelArchitectureCollector_CleanSARIFReturnsEvidenceWithoutViolations(t *testing.T) {
	clean := []byte(`{"runs":[{"results":[]}]}`)
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {clean}}}
	c := collector.NewBazelArchitectureCollector(runner)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "archtest (go)", found[0].Source)
	assert.Empty(t, found[0].Architecture.Violations)
	assert.Len(t, run.SARIFDocs, 1)
	assert.Empty(t, run.Unreported)
}

func TestBazelArchitectureCollector_NoArchAspectsForUnknownLanguage(t *testing.T) {
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelArchitectureCollector(r)

	ev, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{}, nil)

	require.NoError(t, err)
	assert.Empty(t, ev)
	assert.Nil(t, run.SARIFDocs)
	assert.Empty(t, run.Unreported)
}

func TestBazelArchitectureCollector_RunnerError(t *testing.T) {
	r := &fakeAnalysisRunner{err: fmt.Errorf("bazel failed")}
	c := collector.NewBazelArchitectureCollector(r)

	_, _, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "run archtest")
}

func TestBazelArchitectureCollector_InvalidSARIF(t *testing.T) {
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {[]byte("{invalid}")}}}
	c := collector.NewBazelArchitectureCollector(r)

	_, _, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse archtest SARIF")
}

func TestBazelArchitectureCollector_ParsesViolations(t *testing.T) {
	archSarif := []byte(`{"runs":[{"results":[{"ruleId":"layer_violation","message":{"text":"forbidden"},"properties":{"sourcePkg":"api","targetPkg":"domain"}}]}]}`)
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {archSarif}}}
	c := collector.NewBazelArchitectureCollector(runner)

	ev, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, ev, 1)
	assert.Equal(t, "architecture", ev[0].Subtype)
	assert.Len(t, ev[0].Architecture.Violations, 1)
	assert.Len(t, run.SARIFDocs, 1)
}

func TestBazelArchitectureCollector_SameViolationFromSeveralTargetsIsReportedOnce(t *testing.T) {
	doc := []byte(`{"runs":[{"results":[{"ruleId":"web-shared-is-the-bottom","message":{"text":"shared/a.ts imports app/App"},"properties":{"sourcePkg":"web_shared","targetPkg":"web_app"}}]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {doc, doc, doc}}}
	c := collector.NewBazelArchitectureCollector(r)

	ev, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, ev, 1)
	assert.Len(t, ev[0].Architecture.Violations, 1)
	assert.Len(t, run.SARIFDocs, 3, "raw documents are kept as submitted")
}

func TestBazelArchitectureCollector_DifferentViolationsOfTheSameRuleAreKept(t *testing.T) {
	first := []byte(`{"runs":[{"results":[{"ruleId":"r","message":{"text":"shared/a.ts imports app/App"},"properties":{"sourcePkg":"web_shared","targetPkg":"web_app"}}]}]}`)
	second := []byte(`{"runs":[{"results":[{"ruleId":"r","message":{"text":"shared/b.ts imports app/App"},"properties":{"sourcePkg":"web_shared","targetPkg":"web_app"}}]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {first, second, first}}}
	c := collector.NewBazelArchitectureCollector(r)

	ev, _, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, ev, 1)
	assert.Len(t, ev[0].Architecture.Violations, 2)
}

func TestBazelArchitectureCollector_CarriesTheBuildWarningOfTheRun(t *testing.T) {
	clean := []byte(`{"runs":[{"results":[]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {clean}}, buildWarning: fmt.Errorf("bazel build had failures")}
	c := collector.NewBazelArchitectureCollector(r)

	_, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Equal(t, "bazel build had failures", run.BuildWarning)
}

func TestBazelArchitectureCollector_CarriesTheBuildWarningWhenNothingWasSubmitted(t *testing.T) {
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}, buildWarning: fmt.Errorf("bazel build had failures")}
	c := collector.NewBazelArchitectureCollector(r)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Empty(t, found)
	assert.Equal(t, "bazel build had failures", run.BuildWarning)
}

func TestBazelArchitectureCollector_EveryArchtestThatReportedIsItsOwnEvidenceNamedAfterItsLanguage(t *testing.T) {
	goDoc := []byte(`{"runs":[{"results":[{"ruleId":"r","message":{"text":"a imports b"},"properties":{"sourcePkg":"a","targetPkg":"b"}}]}]}`)
	tsDoc := []byte(`{"runs":[{"results":[]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {goDoc}, "typescript_archtest_submission_aspect": {tsDoc}}}
	c := collector.NewBazelArchitectureCollector(r)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//..."}, map[string][]string{"typescript": {"archtest"}, "go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, "archtest (go)", found[0].Source)
	assert.Len(t, found[0].Architecture.Violations, 1)
	assert.Equal(t, "archtest (typescript)", found[1].Source)
	assert.Empty(t, found[1].Architecture.Violations)
	assert.Empty(t, run.Unreported)
}

func TestBazelArchitectureCollector_AnArchtestThatLeftNoReportIsSaidWhileTheOthersAreKept(t *testing.T) {
	goDoc := []byte(`{"runs":[{"results":[]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {goDoc}}}
	c := collector.NewBazelArchitectureCollector(r)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//..."}, map[string][]string{"go": {"archtest"}, "typescript": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "archtest (go)", found[0].Source)
	assert.Equal(t, []string{"archtest (typescript)"}, run.Unreported)
}

const dependencyReport = `{"runs":[{"results":[],"properties":{"layerDependencies":[{"sourceLayer":"ui","targetLayer":"domain","sourcePkg":"ui/a","targetPkg":"domain/b","file":"ui/a/a.go","line":3}]}}]}`

func TestBazelArchitectureCollector_GivesTheDependenciesOfEveryReport(t *testing.T) {
	second := `{"runs":[{"results":[],"properties":{"layerDependencies":[]}}]}`
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {[]byte(dependencyReport), []byte(second)}}}

	_, run, err := collector.NewBazelArchitectureCollector(runner).CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.Len(t, run.LayerDependencies, 1)
	assert.Equal(t, "ui", run.LayerDependencies[0].SourceLayer)
	assert.Empty(t, run.WithoutLayerDependencies)
}

func TestBazelArchitectureCollector_SaysWhichSourceHasAReportThatDoesNotSayItsDependencies(t *testing.T) {
	older := `{"runs":[{"results":[]}]}`
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {[]byte(dependencyReport), []byte(older)}}}

	_, run, err := collector.NewBazelArchitectureCollector(runner).CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"archtest (go)"}, run.WithoutLayerDependencies)
}

func TestBazelArchitectureCollector_AModuleFileThatCannotBeReadStopsTheRun(t *testing.T) {
	analysis := &fakeAnalysisRunner{}
	c := collector.NewBazelArchitectureCollector(analysis)

	_, _, err := c.CollectViolations(context.Background(), workspaceWithAnUnreadableModule(t), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "module file")
	assert.Empty(t, analysis.config.Workspace)
}

func TestBazelArchitectureCollector_SaysInWhichPackageEachReportFileIs(t *testing.T) {
	workspace := t.TempDir()
	for _, pkg := range []string{"pkg/a", "pkg/b"} {
		require.NoError(t, os.MkdirAll(filepath.Join(workspace, pkg), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(workspace, pkg, "BUILD.bazel"), nil, 0o600))
	}
	clean := []byte(`{"runs":[{"results":[]}]}`)
	runner := &fakeAnalysisRunner{files: map[string][]runner.SARIFFile{"go_archtest_submission_aspect": {
		{Name: "pkg/a/a.archtest.sarif", Data: clean},
		{Name: "pkg/b/sub/b.archtest.sarif", Data: clean},
	}}}
	c := collector.NewBazelArchitectureCollector(runner)

	_, run, err := c.CollectViolations(context.Background(), workspace, []string{"//pkg/..."}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"pkg/a", "pkg/b"}, run.Packages["archtest (go)"])
}
