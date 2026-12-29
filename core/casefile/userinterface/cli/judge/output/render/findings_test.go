package render_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
)

func TestFindingsBlockEmpty(t *testing.T) {
	got := render.FindingsBlock(nil)
	assert.Equal(t, "", got)
}

func TestFindingsBlockSingleFile(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "server/api.go", Line: 42, Severity: "error", Message: "null check missing", Tool: "PMD", RuleID: "NullCheck"},
		{FilePath: "server/api.go", Line: 18, Severity: "warning", Message: "exposed field", Tool: "SpotBugs", RuleID: "EI_EXPOSE"},
	}

	got := render.FindingsBlock(findings)

	assert.Contains(t, got, "server/api.go")
	assert.Contains(t, got, "null check missing")
	assert.Contains(t, got, "exposed field")
	assert.Contains(t, got, "PMD:NullCheck")
	assert.Contains(t, got, "SpotBugs:EI_EXPOSE")
}

func TestFindingsBlockMultipleFiles(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "z/last.go", Line: 1, Severity: "note", Message: "msg-z", Tool: "T", RuleID: "R"},
		{FilePath: "a/first.go", Line: 1, Severity: "note", Message: "msg-a", Tool: "T", RuleID: "R"},
	}

	got := render.FindingsBlock(findings)

	aPos := indexOf(got, "a/first.go")
	zPos := indexOf(got, "z/last.go")
	assert.Greater(t, zPos, aPos)
}

func TestFindingsBlockSortedByLine(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "main.go", Line: 99, Severity: "error", Message: "late", Tool: "T", RuleID: "R"},
		{FilePath: "main.go", Line: 3, Severity: "warning", Message: "early", Tool: "T", RuleID: "R"},
	}

	got := render.FindingsBlock(findings)

	earlyPos := indexOf(got, "early")
	latePos := indexOf(got, "late")
	assert.Greater(t, latePos, earlyPos)
}

func TestViolationsBlockEmpty(t *testing.T) {
	got := render.ViolationsBlock(nil)
	assert.Equal(t, "", got)
}

func TestViolationsBlockSingle(t *testing.T) {
	violations := []render.ViolationItem{
		{Rule: "LayerRule", SourcePkg: "server/api", TargetPkg: "server/auth", Message: "forbidden import"},
	}

	got := render.ViolationsBlock(violations)

	assert.Contains(t, got, "arch/violations")
	assert.Contains(t, got, "LayerRule")
	assert.Contains(t, got, "server/api")
	assert.Contains(t, got, "server/auth")
	assert.Contains(t, got, "forbidden import")
}

func TestFindingsBlockNewBadge(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "main.go", Line: 10, Severity: "error", Message: "issue", Tool: "T", RuleID: "R", IsNew: true},
		{FilePath: "main.go", Line: 20, Severity: "warning", Message: "old issue", Tool: "T", RuleID: "R2", IsNew: false},
	}

	got := render.FindingsBlock(findings)

	assert.Contains(t, got, "NEW")
	newPos := indexOf(got, "NEW")
	oldPos := indexOf(got, "old issue")
	assert.Greater(t, oldPos, newPos)
}

func TestToolSummaryEmpty(t *testing.T) {
	got := render.ToolSummary(nil)
	assert.Equal(t, "", got)
}

func TestToolSummarySingleTool(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "a.go", Line: 1, Severity: "error", Message: "m", Tool: "PMD", RuleID: "R1"},
		{FilePath: "b.go", Line: 2, Severity: "warning", Message: "m", Tool: "PMD", RuleID: "R2"},
	}

	got := render.ToolSummary(findings)

	assert.Contains(t, got, "PMD: 2")
}

func TestToolSummaryMultipleToolsSortedAlphabetically(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "a.go", Line: 1, Severity: "error", Message: "m", Tool: "SpotBugs", RuleID: "R"},
		{FilePath: "b.go", Line: 2, Severity: "error", Message: "m", Tool: "PMD", RuleID: "R"},
		{FilePath: "c.go", Line: 3, Severity: "error", Message: "m", Tool: "golangci-lint", RuleID: "R"},
	}

	got := render.ToolSummary(findings)

	assert.Contains(t, got, "PMD: 1")
	assert.Contains(t, got, "SpotBugs: 1")
	assert.Contains(t, got, "golangci-lint: 1")

	pmdPos := indexOf(got, "PMD")
	spotPos := indexOf(got, "SpotBugs")
	goPos := indexOf(got, "golangci-lint")
	assert.Greater(t, spotPos, pmdPos)
	assert.Greater(t, goPos, spotPos)
}

func TestToolSummaryCountsAccurate(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "a.go", Line: 1, Severity: "error", Message: "m", Tool: "PMD", RuleID: "R1"},
		{FilePath: "b.go", Line: 2, Severity: "error", Message: "m", Tool: "PMD", RuleID: "R2"},
		{FilePath: "c.go", Line: 3, Severity: "error", Message: "m", Tool: "PMD", RuleID: "R3"},
		{FilePath: "d.go", Line: 4, Severity: "error", Message: "m", Tool: "SpotBugs", RuleID: "R1"},
	}

	got := render.ToolSummary(findings)

	assert.Contains(t, got, "PMD: 3")
	assert.Contains(t, got, "SpotBugs: 1")
}

func deltaOf(change float64) *float64 { return &change }

func measured(percent float64) *float64 { return &percent }

func TestDeltaSummary_ACoverageThatWasNotComparedShowsOnlyThePercentage(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(40.5), nil, 0, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "coverage: 40.5%")
	assert.NotContains(t, got, "40.5% (")
}

func TestDeltaSummary_ACoverageMeasuredAtZeroIsShown(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(0), nil, 0, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "coverage: 0.0%")
}

func TestDeltaSummary_ACoverageNobodyMeasuredIsNotShown(t *testing.T) {
	got := render.DeltaSummary(42, 0, nil, nil, 0, 0, 42, true, "", render.ArchSummary{})

	assert.NotContains(t, got, "coverage")
}

func TestDeltaSummary_ACoverageThatDidNotChangeSaysSo(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(40.5), deltaOf(0), 0, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "coverage: 40.5% (=0.0%)")
}

func TestDeltaSummary_ALossThatRoundsToAFewTenthsIsNotAnEqualSign(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(40.5), deltaOf(-0.004), 0, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "coverage: 40.5% (↓0.1%)")
}

func TestDeltaSummary_AGainThatRoundsToNothingIsNotAnArrowUp(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(40.5), deltaOf(0.004), 0, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "coverage: 40.5% (=0.0%)")
}

func TestDeltaSummary_NoPrevious(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(80.0), nil, 0, 0, 0, false, "", render.ArchSummary{})
	assert.Equal(t, "", got)
}

func TestDeltaSummary_Improvement(t *testing.T) {
	got := render.DeltaSummary(42, -5, measured(80.0), deltaOf(5.0), 3, 8, 31, true, "", render.ArchSummary{})

	assert.Contains(t, got, "42 findings")
	assert.Contains(t, got, "↓5 against the baseline")
	assert.Contains(t, got, "3 new")
	assert.Contains(t, got, "8 fixed")
	assert.Contains(t, got, "31 existing")
	assert.Contains(t, got, "↑5.0%")
}

func TestDeltaSummary_Regression(t *testing.T) {
	got := render.DeltaSummary(50, 8, measured(70.0), deltaOf(-10.0), 8, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "↑8 against the baseline")
	assert.Contains(t, got, "↓10.0%")
}

func TestDeltaSummary_NoChange(t *testing.T) {
	got := render.DeltaSummary(42, 0, measured(80.0), deltaOf(0), 0, 0, 42, true, "", render.ArchSummary{})

	assert.Contains(t, got, "no change")
	assert.Contains(t, got, "0 new")
	assert.Contains(t, got, "0 fixed")
	assert.Contains(t, got, "42 existing")
}

func TestDeltaSummary_WithArchViolations(t *testing.T) {
	got := render.DeltaSummary(10, 0, measured(80.0), nil, 0, 0, 10, true, "", render.ArchSummary{Compared: true, Total: 99, Net: 7, New: 2, Fixed: 1, Existing: 3})

	assert.Contains(t, got, "99 violations")
	assert.Contains(t, got, "↑7 against the baseline")
	assert.Contains(t, got, "2 new")
	assert.Contains(t, got, "1 fixed")
	assert.Contains(t, got, "3 existing (arch)")
}

func TestDeltaSummary_ArchOnlyNoPrevious(t *testing.T) {
	got := render.DeltaSummary(10, 0, measured(0), nil, 0, 0, 0, false, "", render.ArchSummary{Compared: true, Total: 3, New: 1, Existing: 2})

	assert.NotEqual(t, "", got)
	assert.Contains(t, got, "3 violations")
	assert.Contains(t, got, "1 new")
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func TestFindingsBlockTagsBridgeFindingsAsNotGuaranteed(t *testing.T) {
	findings := []render.FindingItem{
		{FilePath: "a.sh", Line: 2, Severity: "warning", Message: "quote it", Tool: "shellcheck", RuleID: "SC2086", IsBridge: true},
		{FilePath: "a.go", Line: 1, Severity: "error", Message: "unchecked", Tool: "golangci-lint", RuleID: "errcheck"},
	}

	got := render.FindingsBlock(findings)

	assert.Contains(t, got, "shellcheck:SC2086")
	assert.Contains(t, got, "bridge — not guaranteed by gavel")
	assert.Equal(t, 1, strings.Count(got, "bridge — not guaranteed by gavel"), "catalog findings are not tagged")
}

func TestToolSummaryTagsBridgeTools(t *testing.T) {
	findings := []render.FindingItem{
		{Tool: "shellcheck", IsBridge: true},
		{Tool: "golangci-lint"},
	}

	got := render.ToolSummary(findings)

	assert.Contains(t, got, "golangci-lint: 1")
	assert.Contains(t, got, "shellcheck (bridge): 1")
}

func TestViolationsBlockOfACircleHasNoArrowToNowhere(t *testing.T) {
	violations := []render.ViolationItem{{Rule: "detect_cycles", SourcePkg: "application,platform", Message: "circle"}}

	got := render.ViolationsBlock(violations)

	assert.Contains(t, got, "application,platform")
	assert.NotContains(t, got, "→")
}

func TestDeltaSummary_AnIncompleteAnalysisSaysWhatIsNewAndNotWhatWasFixed(t *testing.T) {
	got := render.DeltaSummary(3, 0, measured(80.0), nil, 2, 0, 0, true, "the analysis is incomplete", render.ArchSummary{Compared: true, Total: 1, New: 1})

	assert.Contains(t, got, "3 findings, 2 new (the analysis is incomplete, so what was fixed is not known)")
	assert.Contains(t, got, "1 violations, 1 new (the analysis is incomplete, so what was fixed is not known)")
	assert.NotContains(t, got, "no change")
	assert.NotContains(t, got, "0 new")
	assert.NotContains(t, got, "0 existing")
}

func TestDeltaSummary_NoChangeIsSaidOnlyWhenNothingChanged(t *testing.T) {
	same := render.DeltaSummary(5, 0, measured(80.0), nil, 0, 0, 5, true, "", render.ArchSummary{})
	swapped := render.DeltaSummary(5, 0, measured(80.0), nil, 2, 2, 3, true, "", render.ArchSummary{})

	assert.Contains(t, same, "5 findings (no change)")
	assert.NotContains(t, swapped, "(no change)")
	assert.Contains(t, swapped, "5 findings (no net change against the baseline)")
}
