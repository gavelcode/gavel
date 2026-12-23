package collector_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/collector"
)

var _ collectevidence.ArchitectureCollector = (*collector.BazelArchitectureCollector)(nil)

func TestBazelArchitectureCollector_AspectsThatReportedNothingReturnNoEvidence(t *testing.T) {
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelArchitectureCollector(runner)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Nil(t, found, "nothing was evaluated, so nothing may be recorded as clean")
	assert.Empty(t, run.SARIFDocs)
}

func TestBazelArchitectureCollector_CleanSARIFReturnsEvidenceWithoutViolations(t *testing.T) {
	clean := []byte(`{"runs":[{"results":[]}]}`)
	runner := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {clean}}}
	c := collector.NewBazelArchitectureCollector(runner)

	found, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Empty(t, found.Architecture.Violations)
	assert.Len(t, run.SARIFDocs, 1)
}

func TestBazelArchitectureCollector_NoArchAspectsForUnknownLanguage(t *testing.T) {
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{}}
	c := collector.NewBazelArchitectureCollector(r)

	ev, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{}, nil)

	require.NoError(t, err)
	assert.Nil(t, ev)
	assert.Nil(t, run.SARIFDocs)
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
	require.NotNil(t, ev)
	assert.Equal(t, "architecture", ev.Subtype)
	assert.Len(t, ev.Architecture.Violations, 1)
	assert.Len(t, run.SARIFDocs, 1)
}

func TestBazelArchitectureCollector_SameViolationFromSeveralTargetsIsReportedOnce(t *testing.T) {
	doc := []byte(`{"runs":[{"results":[{"ruleId":"web-shared-is-the-bottom","message":{"text":"shared/a.ts imports app/App"},"properties":{"sourcePkg":"web_shared","targetPkg":"web_app"}}]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {doc, doc, doc}}}
	c := collector.NewBazelArchitectureCollector(r)

	ev, run, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	require.NotNil(t, ev)
	assert.Len(t, ev.Architecture.Violations, 1)
	assert.Len(t, run.SARIFDocs, 3, "raw documents are kept as submitted")
}

func TestBazelArchitectureCollector_DifferentViolationsOfTheSameRuleAreKept(t *testing.T) {
	first := []byte(`{"runs":[{"results":[{"ruleId":"r","message":{"text":"shared/a.ts imports app/App"},"properties":{"sourcePkg":"web_shared","targetPkg":"web_app"}}]}]}`)
	second := []byte(`{"runs":[{"results":[{"ruleId":"r","message":{"text":"shared/b.ts imports app/App"},"properties":{"sourcePkg":"web_shared","targetPkg":"web_app"}}]}]}`)
	r := &fakeAnalysisRunner{sarifFiles: map[string][][]byte{"go_archtest_submission_aspect": {first, second, first}}}
	c := collector.NewBazelArchitectureCollector(r)

	ev, _, err := c.CollectViolations(context.Background(), t.TempDir(), []string{"//pkg:lib"}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Len(t, ev.Architecture.Violations, 2)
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
	assert.Nil(t, found)
	assert.Equal(t, "bazel build had failures", run.BuildWarning)
}
