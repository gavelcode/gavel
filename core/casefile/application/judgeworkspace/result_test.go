package judgeworkspace_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

func TestAFindingIsNewOrExistingOnlyWhenThereWasABaselineToCompareWith(t *testing.T) {
	compared := judgeworkspace.ProjectResult{Delta: judgeworkspace.Delta{HasPrevious: true, HasPreviousFindings: true, NewFingerprints: map[string]bool{"fresh": true}}}
	alone := judgeworkspace.ProjectResult{Delta: judgeworkspace.Delta{NewFingerprints: map[string]bool{"fresh": true}}}

	assert.Equal(t, "new", compared.FindingStatus("fresh"))
	assert.Equal(t, "existing", compared.FindingStatus("old"))
	assert.Empty(t, alone.FindingStatus("fresh"), "nothing was compared, so nothing is new")
}

func TestAViolationIsNewOrExistingOnlyWhenThereWasAnArchitectureBaselineToCompareWith(t *testing.T) {
	violation := evidencedto.Violation{Rule: "deny", SourcePkg: "a", TargetPkg: "b"}
	compared := judgeworkspace.ProjectResult{Delta: judgeworkspace.Delta{HasArchPrevious: true, NewViolationIDs: map[string]bool{violation.ID(): true}}}
	alone := judgeworkspace.ProjectResult{Delta: judgeworkspace.Delta{NewViolationIDs: map[string]bool{violation.ID(): true}}}

	assert.Equal(t, "new", compared.ViolationStatus(violation))
	assert.Equal(t, "existing", compared.ViolationStatus(evidencedto.Violation{Rule: "deny", SourcePkg: "c", TargetPkg: "d"}))
	assert.Empty(t, alone.ViolationStatus(violation))
}

func TestTheStoredVerdictKeepsWhatAReportNeeds(t *testing.T) {
	startedAt := time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC)
	violation := evidencedto.Violation{Rule: "deny", SourcePkg: "a", TargetPkg: "b", Message: "forbidden"}
	result := judgeworkspace.ProjectResult{
		Name: "core", Verdict: "fail", CommitSHA: "abc", Branch: "main", StartedAt: startedAt,
		CoveragePercent: 85.5,
		Findings: []evidencedto.Finding{
			{Tool: "revive", RuleID: "r", Severity: "error", FilePath: "a.go", Line: 3, Message: "m", FingerprintID: "fresh"},
			{Tool: "revive", RuleID: "r", Severity: "warning", FilePath: "b.go", Line: 4, Message: "n", FingerprintID: "old", Provenance: "bridge"},
		},
		Violations: []evidencedto.Violation{violation},
		Delta: judgeworkspace.Delta{
			HasPrevious: true, HasPreviousFindings: true, NewCount: 1, FixedCount: 2, WhyFixedUnknown: "the analysis is incomplete", ExistingCount: 1, NewFingerprints: map[string]bool{"fresh": true},
			HasArchPrevious: true, NewViolationIDs: map[string]bool{violation.ID(): true},
		},
	}

	stored := result.Stored()

	assert.Equal(t, "core", stored.Name)
	assert.Equal(t, "fail", stored.Outcome)
	assert.Equal(t, "abc", stored.CommitSHA)
	assert.Equal(t, "main", stored.Branch)
	assert.Equal(t, startedAt, stored.StartedAt)
	require.NotNil(t, stored.CoveragePercent)
	assert.Equal(t, 85.5, *stored.CoveragePercent)
	assert.Equal(t, []storedverdicts.Finding{
		{Tool: "revive", RuleID: "r", Severity: "error", FilePath: "a.go", Line: 3, Message: "m", Fingerprint: "fresh", Status: "new", Provenance: "catalog"},
		{Tool: "revive", RuleID: "r", Severity: "warning", FilePath: "b.go", Line: 4, Message: "n", Fingerprint: "old", Status: "existing", Provenance: "bridge"},
	}, stored.Findings)
	assert.Equal(t, []storedverdicts.Violation{{Rule: "deny", SourcePkg: "a", TargetPkg: "b", Message: "forbidden", Status: "new"}}, stored.Violations)
	assert.Equal(t, &storedverdicts.Delta{HasPrevious: true, NewCount: 1, FixedCount: 2, WhyFixedUnknown: "the analysis is incomplete", ExistingCount: 1}, stored.Delta)
}

func TestTheStoredVerdictHasNoCoverageWhenNoneWasMeasured(t *testing.T) {
	assert.Nil(t, judgeworkspace.ProjectResult{CoveragePercent: 80, CoverageSkipped: true}.Stored().CoveragePercent, "a quick run measures none")
	assert.Nil(t, judgeworkspace.ProjectResult{CoveragePercent: 0, NoCoverageData: true}.Stored().CoveragePercent, "no data is not zero")
	zero := judgeworkspace.ProjectResult{CoveragePercent: 0}.Stored().CoveragePercent
	require.NotNil(t, zero, "a measured zero is a coverage")
	assert.Zero(t, *zero)
}

func TestTheStoredVerdictHasNoDeltaWhenNothingWasCompared(t *testing.T) {
	assert.Nil(t, judgeworkspace.ProjectResult{Name: "core"}.Stored().Delta)
	assert.NotNil(t, judgeworkspace.ProjectResult{Delta: judgeworkspace.Delta{HasArchPrevious: true}}.Stored().Delta)
}

func TestTheStoredVerdictHasNoStartWhenTheRunHasNone(t *testing.T) {
	assert.True(t, judgeworkspace.ProjectResult{Name: "core"}.Stored().StartedAt.IsZero())
}

func TestAStoredVerdictSaysItWasAnAbsoluteRunAndWhichToolsDidNotRunInFull(t *testing.T) {
	result := judgeworkspace.ProjectResult{
		Name:    "core",
		Verdict: "pass",
		Newness: judgeworkspace.Newness{Findings: judgeworkspace.AbsoluteRun, Violations: judgeworkspace.AbsoluteRun},
		ToolFailures: []evidencedto.ToolFailure{
			{Tool: "revive", Reason: "timed out", Degraded: true, Provenance: "catalog"},
		},
	}

	stored := result.Stored()

	assert.True(t, stored.Absolute)
	assert.Equal(t, []storedverdicts.ToolFailure{{Tool: "revive", Reason: "timed out", Degraded: true}}, stored.ToolFailures)
	assert.False(t, judgeworkspace.ProjectResult{Name: "web"}.Stored().Absolute)
}

func TestAProjectNobodyAnalysedSaysSo(t *testing.T) {
	assert.True(t, judgeworkspace.ProjectResult{Name: "core"}.NobodyLooked())
	assert.True(t, judgeworkspace.ProjectResult{Name: "core", TargetFile: "docs/a.md", ReportedTools: []string{}}.NobodyLooked())
	assert.False(t, judgeworkspace.ProjectResult{Name: "core", ReportedTools: []string{"golangci-lint"}}.NobodyLooked())
}

func TestWhatMakesTheCoverageOfAProjectIncomplete(t *testing.T) {
	cases := map[string]struct {
		result judgeworkspace.ProjectResult
		want   bool
	}{
		"nothing noted":                     {judgeworkspace.ProjectResult{}, false},
		"tests failed":                      {judgeworkspace.ProjectResult{CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageIncompleteTestsFailed}}}, true},
		"no tests":                          {judgeworkspace.ProjectResult{CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageNoTests}}}, true},
		"coverage run partial":              {judgeworkspace.ProjectResult{CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial}}}, true},
		"test run incomplete":               {judgeworkspace.ProjectResult{CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.TestRunIncomplete}}}, true},
		"build with failures":               {judgeworkspace.ProjectResult{BuildWarning: "//core:lib failed to build"}, true},
		"tests failed and left no coverage": {judgeworkspace.ProjectResult{NoCoverageData: true, CoverageLostToFailedTests: true}, true},
		"nothing to count":                  {judgeworkspace.ProjectResult{CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageNothingToCount}}}, false},
		"changed lines unknown":             {judgeworkspace.ProjectResult{CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.ChangedLinesUndetermined}}}, false},
		"a tool failed to report":           {judgeworkspace.ProjectResult{ToolFailures: []evidencedto.ToolFailure{{Tool: "semgrep", Reason: "crashed"}}}, false},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.want, each.result.CoverageIncomplete())
		})
	}
}

func TestAProjectSaysOnceWhetherItsAnalysisIsIncomplete(t *testing.T) {
	failed := judgeworkspace.ProjectResult{Name: "core", ToolFailures: []evidencedto.ToolFailure{{Tool: "semgrep", Reason: "crashed"}}}
	partial := judgeworkspace.ProjectResult{Name: "core", ToolFailures: []evidencedto.ToolFailure{{Tool: "revive", Reason: "timed out", Degraded: true}}}
	complete := judgeworkspace.ProjectResult{Name: "core"}

	assert.True(t, failed.AnalysisIncomplete())
	assert.True(t, partial.AnalysisIncomplete())
	assert.False(t, complete.AnalysisIncomplete())
	assert.True(t, failed.Stored().AnalysisIncomplete)
	assert.False(t, complete.Stored().AnalysisIncomplete)
}

func TestAProjectThatWasNotJudgedHasNoCoverageMeasured(t *testing.T) {
	cases := map[string]struct {
		result   judgeworkspace.ProjectResult
		judged   bool
		measured bool
	}{
		"judged with data":      {result: judgeworkspace.ProjectResult{CoveragePercent: 80}, judged: true, measured: true},
		"judged with a zero":    {result: judgeworkspace.ProjectResult{}, judged: true, measured: true},
		"quick":                 {result: judgeworkspace.ProjectResult{CoverageSkipped: true}, judged: true},
		"judged without data":   {result: judgeworkspace.ProjectResult{NoCoverageData: true}, judged: true},
		"not judged":            {result: judgeworkspace.ProjectResult{NotJudged: "no target"}},
		"not judged, with data": {result: judgeworkspace.ProjectResult{NotJudged: "no target", CoveragePercent: 80}},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.judged, each.result.Judged())
			assert.Equal(t, each.measured, each.result.CoverageMeasured())
			if !each.measured {
				assert.Nil(t, each.result.Stored().CoveragePercent)
			}
		})
	}
}

func TestAProjectSaysItsMeasuredCoverageAndNothingWhenNobodyMeasuredIt(t *testing.T) {
	zero := judgeworkspace.ProjectResult{Name: "core", CoveragePercent: 0}.MeasuredCoverage()
	quick := judgeworkspace.ProjectResult{Name: "core", CoveragePercent: 80, CoverageSkipped: true}.MeasuredCoverage()
	noData := judgeworkspace.ProjectResult{Name: "core", NoCoverageData: true}.MeasuredCoverage()
	notJudged := judgeworkspace.ProjectResult{Name: "core", CoveragePercent: 80, NotJudged: "nothing to judge"}.MeasuredCoverage()

	require.NotNil(t, zero)
	assert.Zero(t, *zero)
	assert.Nil(t, quick)
	assert.Nil(t, noData)
	assert.Nil(t, notJudged)
}
