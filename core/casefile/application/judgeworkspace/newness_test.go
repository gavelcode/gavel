package judgeworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

func layerViolation(file string) evidencedto.Violation {
	return evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: file + " imports domain"}
}

func TestMapSubmitResult_NewnessOfFindingsComesFromTheComparisonWithTheBaseline(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPreviousFindings: true, NewCount: 2, ExistingCount: 9}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{FindingsCount: 11}, "web", judgeworkspace.Options{})

	assert.Equal(t, judgeworkspace.Compared, got.Newness.Findings)
	assert.Equal(t, 2, got.Newness.NewFindings)
	assert.Equal(t, 9, got.Newness.AcceptedFindings)
}

func TestMapSubmitResult_WithoutABaselineEveryFindingIsNew(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: false}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{FindingsCount: 7}, "web", judgeworkspace.Options{})

	assert.Equal(t, judgeworkspace.NoBaseline, got.Newness.Findings)
	assert.Equal(t, 7, got.Newness.NewFindings)
	assert.Zero(t, got.Newness.AcceptedFindings)
}

func TestMapSubmitResult_ABaselineThatKnowsNoFindingIsNoBaselineForTheFindings(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: true, HasArchPrevious: true, NewViolationsCount: 1}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{FindingsCount: 5}, "web", judgeworkspace.Options{})

	assert.Equal(t, judgeworkspace.NoBaseline, got.Newness.Findings)
	assert.Equal(t, 5, got.Newness.NewFindings)
	assert.Equal(t, judgeworkspace.Compared, got.Newness.Violations)
	assert.Equal(t, "", got.FindingStatus("fp"), "no finding was compared, so none has a status")
}

func TestMapSubmitResult_InAnAbsoluteRunNothingIsNewNorAccepted(t *testing.T) {
	submitted := submit.Result{Counters: finalize.Counters{ViolationsCount: 1}, Delta: finalize.Delta{HasPreviousFindings: true, NewCount: 1, ExistingCount: 6, HasArchPrevious: true, NewViolationsCount: 1, ExistingViolationsCount: 1}}
	collected := collectevidence.Result{FindingsCount: 7, Violations: []evidencedto.Violation{layerViolation("api/a.go")}}

	got := judgeworkspace.MapSubmitResult(submitted, collected, "web", judgeworkspace.Options{Absolute: true})

	assert.Equal(t, judgeworkspace.AbsoluteRun, got.Newness.Findings)
	assert.Equal(t, judgeworkspace.AbsoluteRun, got.Newness.Violations)
	assert.Zero(t, got.Newness.NewFindings)
	assert.Zero(t, got.Newness.AcceptedFindings)
	assert.Zero(t, got.Newness.NewViolations)
	assert.Zero(t, got.Newness.AcceptedViolations)
	assert.Equal(t, 1, got.Newness.TotalViolations)
}

func TestMapSubmitResult_ARunThatCollectedNoArchitectureIsNotAViolationsRunWithoutABaseline(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPreviousFindings: true}}
	withArchitecture := collectevidence.Result{Evidences: []evidencedto.Evidence{{Architecture: &evidencedto.Architecture{}}}}

	without := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})
	with := judgeworkspace.MapSubmitResult(submitted, withArchitecture, "web", judgeworkspace.Options{})
	absolute := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{Absolute: true})

	assert.Equal(t, judgeworkspace.NotCollected, without.Newness.Violations)
	assert.Equal(t, judgeworkspace.NoBaseline, with.Newness.Violations)
	assert.Equal(t, judgeworkspace.AbsoluteRun, absolute.Newness.Violations)
	assert.Equal(t, "not_collected", judgeworkspace.NotCollected.Key())
}

func TestAComparisonSaysInWordsWhyAnAnswerWasNotCompared(t *testing.T) {
	assert.Equal(t, "compared", judgeworkspace.Compared.String())
	assert.Equal(t, "no baseline", judgeworkspace.NoBaseline.String())
	assert.Equal(t, "absolute run", judgeworkspace.AbsoluteRun.String())
}

func TestMapSubmitResult_ViolationsAreCountedByIdentityNotByFile(t *testing.T) {
	first, second := layerViolation("api/a.go"), layerViolation("api/b.go")
	submitted := submit.Result{Delta: finalize.Delta{
		HasArchPrevious: true, NewViolationsCount: 1, ExistingViolationsCount: 2,
		NewViolationIDs: map[string]bool{first.ID(): true},
	}}
	collected := collectevidence.Result{Violations: []evidencedto.Violation{first, second}}

	got := judgeworkspace.MapSubmitResult(submitted, collected, "web", judgeworkspace.Options{})

	assert.Equal(t, judgeworkspace.Compared, got.Newness.Violations)
	assert.Equal(t, 1, got.Newness.NewViolations)
	assert.Equal(t, 2, got.Newness.AcceptedViolations)
}

func TestMapSubmitResult_WithoutABaselineEveryViolationIdentityIsNew(t *testing.T) {
	collected := collectevidence.Result{Violations: []evidencedto.Violation{
		layerViolation("api/a.go"), layerViolation("api/b.go"),
		{Rule: "layer", SourcePkg: "web", TargetPkg: "domain", Message: "web/c.go imports domain"},
	}}

	got := judgeworkspace.MapSubmitResult(submit.Result{Counters: finalize.Counters{ViolationsCount: 2}}, collected, "web", judgeworkspace.Options{})

	assert.Equal(t, judgeworkspace.NoBaseline, got.Newness.Violations)
	assert.Equal(t, 2, got.Newness.NewViolations)
	assert.Zero(t, got.Newness.AcceptedViolations)
}

func TestMapSubmitResult_CoverageWithNoLineToCountIsNotMeasured(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageEmpty: true}, "web", judgeworkspace.Options{})

	assert.True(t, got.NoCoverageData)
}

func TestMapSubmitResult_ACoverageThatWasMeasuredIsNotMarkedUnmeasured(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CovPercent: 80}, "web", judgeworkspace.Options{})

	assert.False(t, got.NoCoverageData)
}

func TestMapSubmitResult_NewCodeWithNothingToCoverIsNotMeasured(t *testing.T) {
	unmeasured := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{}, "web", judgeworkspace.Options{})
	measured := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{NewCodeMeasured: true, NCCPercent: 50}, "web", judgeworkspace.Options{})

	assert.False(t, unmeasured.NewCodeMeasured)
	assert.True(t, measured.NewCodeMeasured)
}

func TestMapSubmitResult_SaysWhichToolsReportedOnTheTargets(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{ReportedTools: []string{"golangci-lint"}}, "web", judgeworkspace.Options{})

	assert.Equal(t, []string{"golangci-lint"}, got.ReportedTools)
}
