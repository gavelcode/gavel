package comparison_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func findingWith(t *testing.T, fingerprint string) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	found, err := finding.NewFinding("tool", "rule", finding.SeverityError, "file.go", 1, "message", id)
	require.NoError(t, err)
	return found
}

func coverageOf(t *testing.T, percent float64) standing.Coverage {
	t.Helper()
	coverage, err := standing.NewCoverage(percent, nil)
	require.NoError(t, err)
	return coverage
}

func standingOf(fingerprints []string, violations standing.Violations, coverage standing.Coverage) standing.Standing {
	return standing.New(casefiletest.KnownFindings(fingerprints), violations, coverage)
}

func standingFiling(filed map[evidence.Subtype][]string) standing.Standing {
	return standing.New(casefiletest.FindingsOf(filed), standing.UnknownViolations(), standing.Unmeasured())
}

func TestARunSpeaksOnlyAboutTheSubtypesItSubmitted(t *testing.T) {
	reference := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}})
	current := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}})

	compared := comparison.Between(reference, current)

	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestASubtypeSubmittedWithoutFindingsResolvesWhatTheReferenceHadUnderIt(t *testing.T) {
	reference := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1", "s2"}})
	current := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil})

	compared := comparison.Between(reference, current)

	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Equal(t, 2, compared.Resolved(evidence.SubtypeSAST))
	assert.Equal(t, 2, compared.Fingerprints().ResolvedCount())
}

func TestAFindingFiledUnderAnotherSubtypeIsExistingAndResolvesNothing(t *testing.T) {
	reference := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeSAST: {"moved"}})
	current := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"moved"}})

	compared := comparison.Between(reference, current)

	assert.False(t, compared.FindingIsNew(findingWith(t, "moved").ID()))
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
	assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
}

func TestADoubtedRunResolvesNothingOfAnySubtype(t *testing.T) {
	reference := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	current := standingFiling(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: nil, evidence.SubtypeSAST: nil})

	partial := comparison.Between(reference, current, comparison.OverPartOfTheProject())
	incomplete := comparison.Between(reference, current.OfAnIncompleteAnalysis())

	for _, compared := range []comparison.Comparison{partial, incomplete} {
		assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
		assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
		assert.Zero(t, compared.Fingerprints().ResolvedCount())
	}
}

func TestBetweenClassifiesTheFindingsAgainstTheReference(t *testing.T) {
	reference := standingOf([]string{"kept", "gone"}, standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf([]string{"kept", "added"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current)

	assert.False(t, compared.FindingIsNew(findingWith(t, "kept").ID()))
	assert.True(t, compared.FindingIsNew(findingWith(t, "added").ID()))
	assert.Equal(t, 1, compared.Fingerprints().NewCount())
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestBetweenIgnoresStoredFingerprintsThatAreNotValid(t *testing.T) {
	reference := standingOf([]string{""}, standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf([]string{"fresh"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current)

	assert.Equal(t, 1, compared.Fingerprints().NewCount())
	assert.Zero(t, compared.Fingerprints().ExistingCount())
}

func TestEveryFindingIsNewAgainstAnEmptyReference(t *testing.T) {
	current := standingOf([]string{"a"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(standing.Standing{}, current)

	assert.True(t, compared.FindingIsNew(findingWith(t, "a").ID()))
	assert.False(t, compared.HasPrevious())
}

func TestHasPreviousWhenTheReferenceKnowsAnything(t *testing.T) {
	reference := standingOf([]string{"a"}, standing.UnknownViolations(), standing.Unmeasured())

	assert.True(t, comparison.Between(reference, standing.Standing{}).HasPrevious())
}

func TestViolationsAreComparedOnlyWhenTheCurrentStandingEvaluatedThem(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"old", "gone"}), standing.Unmeasured())

	evaluated := comparison.Between(reference, standingOf(nil, standing.KnownViolations([]string{"old", "fresh"}), standing.Unmeasured()))
	violations, known := evaluated.Violations()
	require.True(t, known)
	assert.Equal(t, 1, violations.NewCount())
	assert.Equal(t, 1, violations.ExistingCount())
	assert.Equal(t, 1, violations.ResolvedCount())
	assert.False(t, evaluated.ViolationIsNew("old"))
	assert.True(t, evaluated.ViolationIsNew("fresh"))

	skipped := comparison.Between(reference, standingOf(nil, standing.UnknownViolations(), standing.Unmeasured()))
	_, known = skipped.Violations()
	assert.False(t, known)
	assert.False(t, skipped.ViolationIsNew("fresh"))
}

func TestEveryViolationIsNewWhenTheReferenceDoesNotKnowThem(t *testing.T) {
	current := standingOf(nil, standing.KnownViolations([]string{"a", "b"}), standing.Unmeasured())

	compared := comparison.Between(standingOf([]string{"x"}, standing.UnknownViolations(), standing.Unmeasured()), current)

	assert.True(t, compared.ViolationIsNew("a"))
	violations, _ := compared.Violations()
	assert.Equal(t, 2, violations.NewCount())
}

func TestResolvedCountsViolationsForArchitectureAndFindingsOfItsOwnSubtypeForTheRest(t *testing.T) {
	reference := standingOf([]string{"f1", "f2"}, standing.KnownViolations([]string{"v1", "v2", "v3"}), standing.Unmeasured())
	current := standingOf([]string{"f1"}, standing.KnownViolations([]string{"v1"}), standing.Unmeasured())

	compared := comparison.Between(reference, current)

	assert.Equal(t, 2, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
}

func TestResolvedViolationsAreZeroWhenArchitectureWasNotEvaluated(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"v1"}), standing.Unmeasured())

	compared := comparison.Between(reference, standing.Standing{})

	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
}

func TestCoverageChangeNeedsBothCoveragesMeasured(t *testing.T) {
	measured := func(percent float64) standing.Standing {
		return standingOf(nil, standing.UnknownViolations(), coverageOf(t, percent))
	}
	unmeasured := standingOf(nil, standing.UnknownViolations(), standing.Unmeasured())

	change, comparable := comparison.Between(measured(60), measured(75.5)).CoverageChange()
	require.True(t, comparable)
	assert.InDelta(t, 15.5, change, 0.001)

	_, comparable = comparison.Between(unmeasured, measured(75)).CoverageChange()
	assert.False(t, comparable)
	_, comparable = comparison.Between(measured(60), unmeasured).CoverageChange()
	assert.False(t, comparable)
}

func TestFindingsThatWereNotObservedResolveNothing(t *testing.T) {
	reference := standingOf([]string{"a", "b"}, standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current)

	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
}

func TestAnObservedEmptyListOfFindingsResolvesEverythingTheReferenceKnew(t *testing.T) {
	reference := standingOf([]string{"a", "b"}, standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf(nil, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current)

	assert.Equal(t, 2, compared.Fingerprints().ResolvedCount())
	assert.Equal(t, 2, compared.Resolved(evidence.SubtypeCodeQuality))
}

func referenceWithGoneFindingAndViolation() standing.Standing {
	return standingOf([]string{"kept", "gone"}, standing.KnownViolations([]string{"old-violation"}), standing.Unmeasured())
}

func currentWithAddedFindingAndNoViolation() standing.Standing {
	return standingOf([]string{"kept", "added"}, standing.KnownViolations(nil), standing.Unmeasured())
}

func TestBetweenOverPartOfTheProjectCountsNothingResolved(t *testing.T) {
	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation(), comparison.OverPartOfTheProject())

	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	violations, evaluated := compared.Violations()
	assert.True(t, evaluated)
	assert.Zero(t, violations.ResolvedCount())
	assert.False(t, compared.JudgesResolution())
}

func TestBetweenOfAnIncompleteAnalysisCountsNothingResolvedButStillJudgesIt(t *testing.T) {
	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation().OfAnIncompleteAnalysis())

	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	assert.True(t, compared.JudgesResolution())
}

func TestBetweenWithoutAReasonToDoubtCountsEverythingResolved(t *testing.T) {
	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation())

	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeArchitecture))
	assert.True(t, compared.JudgesResolution())
}

func TestBetweenKeepsWhatIsNewWhateverTheReasonToDoubt(t *testing.T) {
	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation().OfAnIncompleteAnalysis(), comparison.OverPartOfTheProject())

	assert.Equal(t, 1, compared.Fingerprints().NewCount())
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
}

func TestHasPreviousViolationsIsTrueOnlyWhenTheReferenceKnewThem(t *testing.T) {
	current := currentWithAddedFindingAndNoViolation()

	known := comparison.Between(referenceWithGoneFindingAndViolation(), current)
	unknown := comparison.Between(standingOf([]string{"kept"}, standing.UnknownViolations(), standing.Unmeasured()), current)
	empty := comparison.Between(standing.Standing{}, current)

	assert.True(t, known.HasPreviousViolations())
	assert.False(t, unknown.HasPreviousViolations())
	assert.False(t, empty.HasPreviousViolations())
}

func violationsSeen(former map[string]string, ids ...string) standing.Standing {
	return standingOf(nil, standing.KnownViolations(ids).FormerlyKnownAs(former), standing.Unmeasured())
}

func TestBetweenTakesAViolationUnderItsFormerNameAsExisting(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}, "r:ui/a->infra/x", "r:ui/b->infra/y")

	compared := comparison.Between(reference, current)

	violations, evaluated := compared.Violations()
	assert.True(t, evaluated)
	assert.Zero(t, violations.NewCount())
	assert.Equal(t, 2, violations.ExistingCount())
	assert.Zero(t, violations.ResolvedCount())
	assert.False(t, compared.ViolationIsNew("r:ui/a->infra/x"))
	assert.False(t, compared.ViolationIsNew("r:ui/b->infra/y"))
}

func TestBetweenTakesAFormerNameThatNoViolationAnswersToAsResolved(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:db/a->infra/x": "r:db:infra"}, "r:db/a->infra/x")

	compared := comparison.Between(reference, current)

	violations, _ := compared.Violations()
	assert.Equal(t, 1, violations.ResolvedCount())
	assert.Equal(t, 1, violations.NewCount())
	assert.True(t, compared.ViolationIsNew("r:db/a->infra/x"))
}

func TestBetweenCountsAViolationAnotherPackageOfTheSameLayersAsNewOnceTheBaselineIsExact(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:ui/a->infra/x"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}, "r:ui/a->infra/x", "r:ui/b->infra/y")

	compared := comparison.Between(reference, current)

	assert.False(t, compared.ViolationIsNew("r:ui/a->infra/x"))
	assert.True(t, compared.ViolationIsNew("r:ui/b->infra/y"))
}

func TestBetweenDoesNotReadAPackagePairNamedLikeLayersAsTheFormerName(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:domain->infrastructure"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:domain/order->infrastructure/db": "r:domain:infrastructure"}, "r:domain/order->infrastructure/db")

	compared := comparison.Between(reference, current)

	assert.True(t, compared.ViolationIsNew("r:domain/order->infrastructure/db"))
}

func TestBetweenOfAnIncompleteAnalysisStillReadsTheFormerNames(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x").OfAnIncompleteAnalysis()

	compared := comparison.Between(reference, current)

	assert.False(t, compared.ViolationIsNew("r:ui/a->infra/x"))
}

func TestTheReferenceKnewTheKindsItWasFiledWith(t *testing.T) {
	reference := standing.New(casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: nil}), standing.KnownViolations(nil), standing.Unmeasured())
	current := standingOf([]string{"f1"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current)

	assert.True(t, compared.ReferenceKnew(evidence.SubtypeCodeQuality))
	assert.True(t, compared.ReferenceKnew(evidence.SubtypeArchitecture))
	assert.False(t, compared.ReferenceKnew(evidence.SubtypeSAST))
}

func TestAnEmptyReferenceKnewNoKind(t *testing.T) {
	empty := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf([]string{"f1"}, standing.KnownViolations([]string{"v1"}), standing.Unmeasured())

	compared := comparison.Between(empty, current)

	assert.False(t, compared.ReferenceKnew(evidence.SubtypeCodeQuality))
	assert.False(t, compared.ReferenceKnew(evidence.SubtypeArchitecture))
}

func TestHasPreviousFindingsIsTrueOnlyWhenTheReferenceKnewFindings(t *testing.T) {
	current := currentWithAddedFindingAndNoViolation()

	knowsFindings := comparison.Between(standingOf([]string{"kept"}, standing.UnknownViolations(), standing.Unmeasured()), current)
	knowsViolationsOnly := comparison.Between(standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"old"}), standing.Unmeasured()), current)
	empty := comparison.Between(standing.Standing{}, current)

	assert.True(t, knowsFindings.HasPreviousFindings())
	assert.True(t, knowsViolationsOnly.HasPrevious())
	assert.False(t, knowsViolationsOnly.HasPreviousFindings())
	assert.False(t, empty.HasPreviousFindings())
}

func scopedCoverage(t *testing.T, percent float64, pattern string, excludes ...string) standing.Coverage {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	excluded := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, each := range excludes {
		exclude, err := projectvo.NewTargetPattern(each)
		require.NoError(t, err)
		excluded = append(excluded, exclude)
	}
	scope, err := projectvo.NewScope(parsed, excluded)
	require.NoError(t, err)
	return coverageOf(t, percent).MeasuredOver(scope)
}

func TestCoverageIsComparedOnlyWithThatOfTheSameScope(t *testing.T) {
	standingOfCoverage := func(coverage standing.Coverage) standing.Standing {
		return standingOf(nil, standing.UnknownViolations(), coverage)
	}
	whole := scopedCoverage(t, 60, "//core/...")

	_, comparable := comparison.Between(standingOfCoverage(whole), standingOfCoverage(scopedCoverage(t, 40, "//core/...", "//core/gen/..."))).CoverageChange()
	assert.False(t, comparable, "other excludes")
	_, comparable = comparison.Between(standingOfCoverage(whole), standingOfCoverage(scopedCoverage(t, 40, "//core/casefile/..."))).CoverageChange()
	assert.False(t, comparable, "other pattern")
	change, comparable := comparison.Between(standingOfCoverage(whole), standingOfCoverage(scopedCoverage(t, 40, "//core/..."))).CoverageChange()
	assert.True(t, comparable)
	assert.InDelta(t, -20, change, 0.001)
	_, comparable = comparison.Between(standingOfCoverage(coverageOf(t, 60)), standingOfCoverage(scopedCoverage(t, 40, "//core/..."))).CoverageChange()
	assert.True(t, comparable, "a baseline written before scopes were kept is compared as it always was")
}

func TestCoverageChangeSaysWhyItIsNotKnown(t *testing.T) {
	standingOfCoverage := func(coverage standing.Coverage) standing.Standing {
		return standingOf(nil, standing.UnknownViolations(), coverage)
	}

	other := comparison.Between(standingOfCoverage(scopedCoverage(t, 60, "//core/...")), standingOfCoverage(scopedCoverage(t, 40, "//core/casefile/...")))
	without := comparison.Between(standingOfCoverage(standing.Unmeasured()), standingOfCoverage(scopedCoverage(t, 40, "//core/...")))

	assert.Equal(t, "the baseline measured another scope", other.WhyCoverageChangeIsUnknown())
	assert.Equal(t, "the baseline has no coverage", without.WhyCoverageChangeIsUnknown())
}

func TestAComparisonSaysWhetherWhatWasFixedIsKnownAndWhyNot(t *testing.T) {
	reference, current := referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation()

	whole := comparison.Between(reference, current)
	partial := comparison.Between(reference, current, comparison.OverPartOfTheProject())
	incomplete := comparison.Between(reference, current.OfAnIncompleteAnalysis())
	both := comparison.Between(reference, current.OfAnIncompleteAnalysis(), comparison.OverPartOfTheProject())

	assert.True(t, whole.ResolvedAreKnown())
	assert.Empty(t, whole.WhyResolvedAreUnknown())
	assert.False(t, partial.ResolvedAreKnown())
	assert.Equal(t, "the run is over part of the project", partial.WhyResolvedAreUnknown())
	assert.False(t, incomplete.ResolvedAreKnown())
	assert.Equal(t, "the analysis is incomplete", incomplete.WhyResolvedAreUnknown())
	assert.Equal(t, "the analysis is incomplete", both.WhyResolvedAreUnknown())
}
