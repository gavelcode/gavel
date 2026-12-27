package collectevidence_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

func circle() []evidencedto.LayerDependency {
	return []evidencedto.LayerDependency{
		{SourceLayer: "ui", TargetLayer: "domain", SourcePkg: "ui/a", TargetPkg: "domain/b", File: "ui/a/a.go", Line: 3},
		{SourceLayer: "domain", TargetLayer: "ui", SourcePkg: "domain/b", TargetPkg: "ui/a", File: "domain/b/b.go", Line: 9},
	}
}

func executeLooking(t *testing.T, arch *fakeArchCollector, detectCycles bool, extra ...collectevidence.CommandOption) collectevidence.Result {
	t.Helper()
	options := append([]collectevidence.CommandOption{collectevidence.WithDetectCycles(detectCycles)}, extra...)
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, options...)
	require.NoError(t, err)
	result, err := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func evidenceOfCycles(result collectevidence.Result) []evidencedto.Evidence {
	var found []evidencedto.Evidence
	for _, item := range architectureEvidencesOf(result) {
		if item.Source == collectevidence.CyclesSource {
			found = append(found, item)
		}
	}
	return found
}

func TestExecute_ACircleBetweenLayersOfDifferentTargetsIsOneViolation(t *testing.T) {
	result := executeLooking(t, &fakeArchCollector{evidence: emptyArchEvidence(), dependencies: circle()}, true)

	found := evidenceOfCycles(result)
	require.Len(t, found, 1)
	require.Len(t, found[0].Architecture.Violations, 1)
	assert.Equal(t, "detect_cycles", found[0].Architecture.Violations[0].Rule)
	assert.Equal(t, "detect_cycles:domain,ui:", found[0].Architecture.Violations[0].ID())
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Len(t, result.Violations, 1)
	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
}

func TestExecute_NoCircleIsEvidenceThatNoneWasFound(t *testing.T) {
	oneWay := circle()[:1]

	result := executeLooking(t, &fakeArchCollector{evidence: emptyArchEvidence(), dependencies: oneWay}, true)

	found := evidenceOfCycles(result)
	require.Len(t, found, 1)
	assert.Empty(t, found[0].Architecture.Violations)
}

func TestExecute_WithoutDetectCyclesNobodyLooksForCircles(t *testing.T) {
	result := executeLooking(t, &fakeArchCollector{evidence: emptyArchEvidence(), dependencies: circle()}, false)

	assert.Empty(t, evidenceOfCycles(result))
	assert.Zero(t, result.ViolationsCount)
}

func TestExecute_ARunOverPartOfTheProjectCannotKnowTheCircles(t *testing.T) {
	arch := &fakeArchCollector{evidence: emptyArchEvidence(), dependencies: circle()}

	result := executeLooking(t, arch, true, collectevidence.WithScopedTargets([]string{"//core:file"}))

	assert.Empty(t, evidenceOfCycles(result))
	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
}

func TestExecute_WhenSomeReportIsMissingOrTheBuildFailedNothingIsSaidOfTheCircles(t *testing.T) {
	cases := map[string]*fakeArchCollector{
		"a report that is missing": {evidence: emptyArchEvidence(), dependencies: circle(), unreported: []string{"archtest (typescript)"}},
		"a failed build":           {evidence: emptyArchEvidence(), dependencies: circle(), buildWarning: "bazel build had failures"},
	}
	for name, arch := range cases {
		t.Run(name, func(t *testing.T) {
			result := executeLooking(t, arch, true)

			assert.Empty(t, evidenceOfCycles(result))
			assert.NotEmpty(t, evidencedto.ExtractToolFailures(result.Evidences))
		})
	}
}

func TestExecute_ReportsThatDoNotSayTheirDependenciesAreADegradedFailureThatNamesTheVersion(t *testing.T) {
	arch := &fakeArchCollector{evidence: emptyArchEvidence(), withoutThem: []string{"archtest (go)"}}

	result := executeLooking(t, arch, true)

	assert.Empty(t, evidenceOfCycles(result))
	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "archtest (go)", failures[0].Tool)
	assert.True(t, failures[0].Degraded)
	assert.Contains(t, failures[0].Reason, "circles between layers were not checked")
	assert.Contains(t, failures[0].Reason, "gavel_tools 0.9.0")
}

func TestExecute_ReportsThatDoNotSayTheirDependenciesAreNotAFailureWhenNobodyLooksForCircles(t *testing.T) {
	arch := &fakeArchCollector{evidence: emptyArchEvidence(), withoutThem: []string{"archtest (go)"}}

	result := executeLooking(t, arch, false)

	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
}

func TestExecute_WhenNoArchitectureToolReportedNothingIsSaidOfTheCircles(t *testing.T) {
	result := executeLooking(t, &fakeArchCollector{dependencies: circle()}, true)

	assert.Empty(t, architectureEvidencesOf(result))
	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
	assert.Zero(t, result.ViolationsCount)
}
