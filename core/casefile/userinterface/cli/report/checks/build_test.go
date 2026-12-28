package checks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/report/checks"
)

func floatPtr(f float64) *float64 { return &f }

func TestConclusionIsFailureWhenAnyProjectFails(t *testing.T) {
	run := checks.Build([]storedverdicts.Verdict{
		{Name: "core", Outcome: "pass"},
		{Name: "web", Outcome: "fail"},
	}, checks.Options{})
	assert.Equal(t, reportchecks.ConclusionFailure, run.Conclusion)
}

func TestConclusionIsSuccessWhenEveryProjectPasses(t *testing.T) {
	run := checks.Build([]storedverdicts.Verdict{
		{Name: "core", Outcome: "pass"},
		{Name: "cli", Outcome: "pass"},
	}, checks.Options{})
	assert.Equal(t, reportchecks.ConclusionSuccess, run.Conclusion)
}

func TestAVerdictThatCouldNotBeReadFailsTheCheckAndIsNamed(t *testing.T) {
	run := checks.Build([]storedverdicts.Verdict{{Name: "core", Outcome: "pass"}}, checks.Options{Unreadable: []string{"web"}})

	assert.Equal(t, reportchecks.ConclusionFailure, run.Conclusion)
	assert.Contains(t, run.Summary, "`web`")
	assert.Contains(t, run.Summary, "gavel judge")
}

func TestConclusionIsFailureForUnknownVerdict(t *testing.T) {
	run := checks.Build([]storedverdicts.Verdict{
		{Name: "core", Outcome: "pass"},
		{Name: "weird", Outcome: "error"},
	}, checks.Options{})
	assert.Equal(t, reportchecks.ConclusionFailure, run.Conclusion,
		"a non-pass verdict must fail the check, not silently go green")
}

func TestSeverityMapsToAnnotationLevel(t *testing.T) {
	v := storedverdicts.Verdict{Name: "core", Outcome: "fail", Findings: []storedverdicts.Finding{
		{Severity: "error", FilePath: "a.go", Line: 1, Status: "new"},
		{Severity: "WARNING", FilePath: "b.go", Line: 2, Status: "new"},
		{Severity: "note", FilePath: "c.go", Line: 3, Status: "new"},
	}}
	run := checks.Build([]storedverdicts.Verdict{v}, checks.Options{})
	require.Len(t, run.Annotations, 3)
	assert.Equal(t, reportchecks.LevelFailure, run.Annotations[0].Level)
	assert.Equal(t, reportchecks.LevelWarning, run.Annotations[1].Level)
	assert.Equal(t, reportchecks.LevelNotice, run.Annotations[2].Level)
}

func TestNewOnlySkipsExistingFindings(t *testing.T) {
	v := storedverdicts.Verdict{Name: "core", Outcome: "fail", Findings: []storedverdicts.Finding{
		{Severity: "error", FilePath: "a.go", Line: 1, Status: "new"},
		{Severity: "error", FilePath: "b.go", Line: 2, Status: "existing"},
	}}
	run := checks.Build([]storedverdicts.Verdict{v}, checks.Options{NewOnly: true})
	require.Len(t, run.Annotations, 1)
	assert.Equal(t, "a.go", run.Annotations[0].Path)
}

func TestNewOnlyKeepsUnknownStatusFindings(t *testing.T) {
	v := storedverdicts.Verdict{Name: "core", Outcome: "fail", Findings: []storedverdicts.Finding{
		{Severity: "error", FilePath: "a.go", Line: 1, Status: ""},
	}}
	run := checks.Build([]storedverdicts.Verdict{v}, checks.Options{NewOnly: true})
	assert.Len(t, run.Annotations, 1, "no-baseline findings must survive new-only")
}

func TestWithoutNewOnlyKeepsExistingFindings(t *testing.T) {
	v := storedverdicts.Verdict{Name: "core", Outcome: "fail", Findings: []storedverdicts.Finding{
		{Severity: "error", FilePath: "a.go", Line: 1, Status: "new"},
		{Severity: "error", FilePath: "b.go", Line: 2, Status: "existing"},
	}}
	run := checks.Build([]storedverdicts.Verdict{v}, checks.Options{NewOnly: false})
	assert.Len(t, run.Annotations, 2)
}

func TestAnnotationCarriesFileLineMessageAndTitle(t *testing.T) {
	v := storedverdicts.Verdict{Name: "core", Outcome: "fail", Findings: []storedverdicts.Finding{
		{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", FilePath: "core/x.go", Line: 10, Message: "unchecked error", Status: "new"},
	}}
	run := checks.Build([]storedverdicts.Verdict{v}, checks.Options{})
	require.Len(t, run.Annotations, 1)
	annotation := run.Annotations[0]
	assert.Equal(t, "core/x.go", annotation.Path)
	assert.Equal(t, 10, annotation.StartLine)
	assert.Equal(t, 10, annotation.EndLine)
	assert.Equal(t, "unchecked error", annotation.Message)
	assert.Contains(t, annotation.Title, "golangci-lint")
	assert.Contains(t, annotation.Title, "errcheck")
}

func TestZeroLineIsClampedToGitHubMinimum(t *testing.T) {
	v := storedverdicts.Verdict{Name: "core", Outcome: "fail", Findings: []storedverdicts.Finding{
		{Severity: "error", FilePath: "core/x.go", Line: 0, Status: "new"},
	}}
	run := checks.Build([]storedverdicts.Verdict{v}, checks.Options{})
	require.Len(t, run.Annotations, 1)
	assert.Equal(t, 1, run.Annotations[0].StartLine)
	assert.Equal(t, 1, run.Annotations[0].EndLine)
}

func TestHeadSHADefaultsToFirstVerdictButOptionWins(t *testing.T) {
	verdicts := []storedverdicts.Verdict{{Name: "core", Outcome: "pass", CommitSHA: "abc123"}}
	assert.Equal(t, "abc123", checks.Build(verdicts, checks.Options{}).HeadSHA)
	assert.Equal(t, "override", checks.Build(verdicts, checks.Options{HeadSHA: "override"}).HeadSHA)
}

func TestCheckNameDefaultsToGavel(t *testing.T) {
	assert.Equal(t, "gavel", checks.Build(nil, checks.Options{}).Name)
	assert.Equal(t, "ci/gavel", checks.Build(nil, checks.Options{CheckName: "ci/gavel"}).Name)
}

func TestSummaryListsProjectsCoverageAndViolations(t *testing.T) {
	verdicts := []storedverdicts.Verdict{
		{Name: "core", Outcome: "pass", CoveragePercent: floatPtr(94.6), Delta: &storedverdicts.Delta{NewCount: 0, FixedCount: 2}},
		{Name: "web", Outcome: "fail", Delta: &storedverdicts.Delta{NewCount: 3},
			Violations: []storedverdicts.Violation{{Rule: "deny", SourcePkg: "web/a", TargetPkg: "web/b", Message: "forbidden import"}}},
	}
	run := checks.Build(verdicts, checks.Options{})
	assert.Contains(t, run.Summary, "core")
	assert.Contains(t, run.Summary, "web")
	assert.Contains(t, run.Summary, "94.6%")
	assert.Contains(t, run.Summary, "Architecture violations")
	assert.Contains(t, run.Summary, "forbidden import")
}

func TestBridgeFindingAnnotationIsMarkedAndCatalogIsNot(t *testing.T) {
	run := checks.Build([]storedverdicts.Verdict{{
		Name: "core", Outcome: "fail",
		Findings: []storedverdicts.Finding{
			{Tool: "shellcheck", RuleID: "SC2086", Severity: "warning", FilePath: "a.sh", Line: 2, Message: "quote it", Provenance: "bridge"},
			{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", FilePath: "a.go", Line: 3, Message: "unchecked", Provenance: "catalog"},
			{Tool: "legacy", RuleID: "R", Severity: "error", FilePath: "b.go", Line: 4, Message: "no provenance"},
		},
	}}, checks.Options{})
	require.Len(t, run.Annotations, 3)
	assert.Equal(t, "quote it (bridge — not guaranteed by gavel)", run.Annotations[0].Message)
	assert.Equal(t, "shellcheck (SC2086)", run.Annotations[0].Title)
	assert.Equal(t, "unchecked", run.Annotations[1].Message)
	assert.Equal(t, "no provenance", run.Annotations[2].Message)
}

func TestSummaryOfACircleBetweenLayersHasNoArrowToNowhere(t *testing.T) {
	verdicts := []storedverdicts.Verdict{{Name: "web", Outcome: "fail",
		Violations: []storedverdicts.Violation{{Rule: "detect_cycles", SourcePkg: "application,platform", Message: "circle"}}}}

	run := checks.Build(verdicts, checks.Options{})

	assert.Contains(t, run.Summary, "`application,platform` (detect_cycles): circle")
	assert.NotContains(t, run.Summary, "→")
}
