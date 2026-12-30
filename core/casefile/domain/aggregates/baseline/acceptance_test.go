package baseline_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func passingOver(t *testing.T, subtypes ...evidence.Subtype) verdict.Result {
	t.Helper()
	rulings := make([]verdict.Ruling, 0, len(subtypes))
	for _, subtype := range subtypes {
		rulings = append(rulings, verdict.NewRuling(subtype, true, ""))
	}
	result, err := verdict.Compose(rulings, evaluatedAt)
	require.NoError(t, err)
	return result
}

func appliedOver(t *testing.T, result verdict.Result) baseline.Baseline {
	t.Helper()
	current := seeded(t, snap([]string{"old", "fixed"}, []string{"old-v", "fixed-v"}, coverageOf(t, 70)))
	current.ApplyVerdict(offer.Of(result, snap([]string{"old", "new"}, []string{"old-v", "new-v"}, coverageOf(t, 90)), time.Time{}))
	return current
}

func TestApplyVerdictOfARunWithoutAQualityGateAcceptsNothingNewAndTakesOutWhatWasFixed(t *testing.T) {
	current := appliedOver(t, passingOver(t))

	assert.Equal(t, []string{"old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
	percent, _ := current.Standing().Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001, "the coverage is recorded as in any passing run")
}

func TestApplyVerdictOfAGateWithOnlyCoverageAcceptsNothingNew(t *testing.T) {
	current := appliedOver(t, passingOver(t, evidence.SubtypeCoverage))

	assert.Equal(t, []string{"old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictOfAGateWithOnlyAFindingsRuleAcceptsTheFindingsAndNotTheViolations(t *testing.T) {
	current := appliedOver(t, passingOver(t, evidence.SubtypeCodeQuality))

	assert.Equal(t, []string{"new", "old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictOfAGateWithOnlyAnArchitectureRuleAcceptsTheViolationsAndNotTheFindings(t *testing.T) {
	current := appliedOver(t, passingOver(t, evidence.SubtypeArchitecture))

	assert.Equal(t, []string{"old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"new-v", "old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictOfAGateWithBothRulesAcceptsBoth(t *testing.T) {
	current := appliedOver(t, passingOver(t, evidence.SubtypeCodeQuality, evidence.SubtypeArchitecture))

	assert.Equal(t, []string{"new", "old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"new-v", "old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictOfARunThatLeftTheTestsOutAcceptsNothingNewEvenWithBothRules(t *testing.T) {
	result, err := verdict.Compose([]verdict.Ruling{
		verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""),
		verdict.NewRuling(evidence.SubtypeArchitecture, true, ""),
		verdict.NotEvaluated(evidence.SubtypeTests),
	}, evaluatedAt)
	require.NoError(t, err)

	current := appliedOver(t, result)

	assert.Equal(t, []string{"old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
}

func TestTheFirstRunOfAProjectWithoutAQualityGateSavesWhatItSaw(t *testing.T) {
	first, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"),
		offer.Of(passingOver(t), snap([]string{"seen"}, []string{"seen-v"}, coverageOf(t, 90)), time.Time{}), standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()))

	require.NoError(t, err)
	assert.Equal(t, []string{"seen"}, first.Own().Standing().Fingerprints())
	assert.Equal(t, []string{"seen-v"}, first.Own().Standing().ViolationIDs())
}
