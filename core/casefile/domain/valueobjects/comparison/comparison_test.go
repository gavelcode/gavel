package comparison_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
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
	return standing.New(standing.KnownFindings(fingerprints), violations, coverage)
}

func TestBetweenClassifiesTheFindingsAgainstTheReference(t *testing.T) {
	reference := standingOf([]string{"kept", "gone"}, standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf([]string{"kept", "added"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current, []finding.Finding{findingWith(t, "kept"), findingWith(t, "added")})

	assert.False(t, compared.FindingIsNew(findingWith(t, "kept").ID()))
	assert.True(t, compared.FindingIsNew(findingWith(t, "added").ID()))
	assert.Len(t, compared.Findings().NewFindings(), 1)
	assert.Len(t, compared.Findings().ExistingFindings(), 1)
	assert.Equal(t, 1, compared.Findings().ResolvedCount())
	assert.Equal(t, 1, compared.Fingerprints().NewCount())
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestBetweenIgnoresStoredFingerprintsThatAreNotValid(t *testing.T) {
	reference := standingOf([]string{""}, standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf([]string{"fresh"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current, []finding.Finding{findingWith(t, "fresh")})

	assert.Len(t, compared.Findings().NewFindings(), 1)
	assert.Empty(t, compared.Findings().ExistingFindings())
}

func TestEveryFindingIsNewAgainstAnEmptyReference(t *testing.T) {
	current := standingOf([]string{"a"}, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(standing.Standing{}, current, []finding.Finding{findingWith(t, "a")})

	assert.True(t, compared.FindingIsNew(findingWith(t, "a").ID()))
	assert.False(t, compared.HasPrevious())
}

func TestHasPreviousWhenTheReferenceKnowsAnything(t *testing.T) {
	reference := standingOf([]string{"a"}, standing.UnknownViolations(), standing.Unmeasured())

	assert.True(t, comparison.Between(reference, standing.Standing{}, nil).HasPrevious())
}

func TestViolationsAreComparedOnlyWhenTheCurrentStandingEvaluatedThem(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"old", "gone"}), standing.Unmeasured())

	evaluated := comparison.Between(reference, standingOf(nil, standing.KnownViolations([]string{"old", "fresh"}), standing.Unmeasured()), nil)
	violations, known := evaluated.Violations()
	require.True(t, known)
	assert.Equal(t, 1, violations.NewCount())
	assert.Equal(t, 1, violations.ExistingCount())
	assert.Equal(t, 1, violations.ResolvedCount())
	assert.False(t, evaluated.ViolationIsNew("old"))
	assert.True(t, evaluated.ViolationIsNew("fresh"))

	skipped := comparison.Between(reference, standingOf(nil, standing.UnknownViolations(), standing.Unmeasured()), nil)
	_, known = skipped.Violations()
	assert.False(t, known)
	assert.False(t, skipped.ViolationIsNew("fresh"))
}

func TestEveryViolationIsNewWhenTheReferenceDoesNotKnowThem(t *testing.T) {
	current := standingOf(nil, standing.KnownViolations([]string{"a", "b"}), standing.Unmeasured())

	compared := comparison.Between(standingOf([]string{"x"}, standing.UnknownViolations(), standing.Unmeasured()), current, nil)

	assert.True(t, compared.ViolationIsNew("a"))
	violations, _ := compared.Violations()
	assert.Equal(t, 2, violations.NewCount())
}

func TestResolvedCountsViolationsForArchitectureAndFindingsForTheRest(t *testing.T) {
	reference := standingOf([]string{"f1", "f2"}, standing.KnownViolations([]string{"v1", "v2", "v3"}), standing.Unmeasured())
	current := standingOf([]string{"f1"}, standing.KnownViolations([]string{"v1"}), standing.Unmeasured())

	compared := comparison.Between(reference, current, []finding.Finding{findingWith(t, "f1")})

	assert.Equal(t, 2, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeSAST))
}

func TestResolvedViolationsAreZeroWhenArchitectureWasNotEvaluated(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"v1"}), standing.Unmeasured())

	compared := comparison.Between(reference, standing.Standing{}, nil)

	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
}

func TestCoverageChangeNeedsBothCoveragesMeasured(t *testing.T) {
	measured := func(percent float64) standing.Standing {
		return standingOf(nil, standing.UnknownViolations(), coverageOf(t, percent))
	}
	unmeasured := standingOf(nil, standing.UnknownViolations(), standing.Unmeasured())

	change, comparable := comparison.Between(measured(60), measured(75.5), nil).CoverageChange()
	require.True(t, comparable)
	assert.InDelta(t, 15.5, change, 0.001)

	_, comparable = comparison.Between(unmeasured, measured(75), nil).CoverageChange()
	assert.False(t, comparable)
	_, comparable = comparison.Between(measured(60), unmeasured, nil).CoverageChange()
	assert.False(t, comparable)
}

func TestFindingsThatWereNotObservedResolveNothing(t *testing.T) {
	reference := standingOf([]string{"a", "b"}, standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current, nil)

	assert.Zero(t, compared.Findings().ResolvedCount())
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
}

func TestAnObservedEmptyListOfFindingsResolvesEverythingTheReferenceKnew(t *testing.T) {
	reference := standingOf([]string{"a", "b"}, standing.UnknownViolations(), standing.Unmeasured())
	current := standingOf(nil, standing.UnknownViolations(), standing.Unmeasured())

	compared := comparison.Between(reference, current, nil)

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
	findings := []finding.Finding{findingWith(t, "kept"), findingWith(t, "added")}

	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation(), findings, comparison.OverPartOfTheProject())

	assert.Zero(t, compared.Findings().ResolvedCount())
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	violations, evaluated := compared.Violations()
	assert.True(t, evaluated)
	assert.Zero(t, violations.ResolvedCount())
	assert.False(t, compared.JudgesResolution())
}

func TestBetweenOfAnIncompleteAnalysisCountsNothingResolvedButStillJudgesIt(t *testing.T) {
	findings := []finding.Finding{findingWith(t, "kept"), findingWith(t, "added")}

	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation().OfAnIncompleteAnalysis(), findings)

	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	assert.True(t, compared.JudgesResolution())
}

func TestBetweenWithoutAReasonToDoubtCountsEverythingResolved(t *testing.T) {
	findings := []finding.Finding{findingWith(t, "kept"), findingWith(t, "added")}

	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation(), findings)

	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeArchitecture))
	assert.True(t, compared.JudgesResolution())
}

func TestBetweenKeepsWhatIsNewWhateverTheReasonToDoubt(t *testing.T) {
	findings := []finding.Finding{findingWith(t, "kept"), findingWith(t, "added")}

	compared := comparison.Between(referenceWithGoneFindingAndViolation(), currentWithAddedFindingAndNoViolation().OfAnIncompleteAnalysis(), findings, comparison.OverPartOfTheProject())

	assert.Len(t, compared.Findings().NewFindings(), 1)
	assert.Len(t, compared.Findings().ExistingFindings(), 1)
	assert.Equal(t, 1, compared.Fingerprints().NewCount())
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
}

func TestHasPreviousViolationsIsTrueOnlyWhenTheReferenceKnewThem(t *testing.T) {
	current := currentWithAddedFindingAndNoViolation()

	known := comparison.Between(referenceWithGoneFindingAndViolation(), current, nil)
	unknown := comparison.Between(standingOf([]string{"kept"}, standing.UnknownViolations(), standing.Unmeasured()), current, nil)
	empty := comparison.Between(standing.Standing{}, current, nil)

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

	compared := comparison.Between(reference, current, nil)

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

	compared := comparison.Between(reference, current, nil)

	violations, _ := compared.Violations()
	assert.Equal(t, 1, violations.ResolvedCount())
	assert.Equal(t, 1, violations.NewCount())
	assert.True(t, compared.ViolationIsNew("r:db/a->infra/x"))
}

func TestBetweenCountsAViolationAnotherPackageOfTheSameLayersAsNewOnceTheBaselineIsExact(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:ui/a->infra/x"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}, "r:ui/a->infra/x", "r:ui/b->infra/y")

	compared := comparison.Between(reference, current, nil)

	assert.False(t, compared.ViolationIsNew("r:ui/a->infra/x"))
	assert.True(t, compared.ViolationIsNew("r:ui/b->infra/y"))
}

func TestBetweenDoesNotReadAPackagePairNamedLikeLayersAsTheFormerName(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:domain->infrastructure"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:domain/order->infrastructure/db": "r:domain:infrastructure"}, "r:domain/order->infrastructure/db")

	compared := comparison.Between(reference, current, nil)

	assert.True(t, compared.ViolationIsNew("r:domain/order->infrastructure/db"))
}

func TestBetweenOfAnIncompleteAnalysisStillReadsTheFormerNames(t *testing.T) {
	reference := standingOf(nil, standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured())
	current := violationsSeen(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x").OfAnIncompleteAnalysis()

	compared := comparison.Between(reference, current, nil)

	assert.False(t, compared.ViolationIsNew("r:ui/a->infra/x"))
}
