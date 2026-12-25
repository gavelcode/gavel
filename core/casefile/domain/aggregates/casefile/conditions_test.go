package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type numbers struct {
	name     string
	operator string
	measured float64
	limit    float64
	unit     string
	passed   bool
}

func numbersOf(ruling verdict.Ruling) []numbers {
	conditions := ruling.Conditions()
	out := make([]numbers, 0, len(conditions))
	for _, condition := range conditions {
		out = append(out, numbers{condition.Name(), condition.Operator().String(), condition.Measured(), condition.Limit(), condition.Unit().String(), condition.Passed()})
	}
	return out
}

func coverageRule(t *testing.T, min float64, options ...qualitygate.RuleOption) qualitygate.Gate {
	t.Helper()
	strategy, err := qualitygate.NewMinPercentage(min)
	require.NoError(t, err)
	rule, err := qualitygate.NewRule(evidence.SubtypeCoverage, strategy, options...)
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)
	return gate
}

func TestJudgeCarriesTheNumbersOfAFailingCoverageRuleAndItsDelta(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 88, testTime), testTime))

	result, _, err := caseF.Judge(coverageRule(t, 90, qualitygate.WithMinDelta(0)), comparedWith(coverageStanding(t, 89)), testTime)

	require.NoError(t, err)
	ruling := result.Rulings()[0]
	assert.Equal(t, "88.0% coverage (min 90.0%); coverage delta -1.0% (min 0.0%)", ruling.Detail())
	assert.Equal(t, []numbers{
		{"coverage", "at_least", 88, 90, "percent", false},
		{"coverage change", "at_least", -1, 0, "percent", false},
	}, numbersOf(ruling))
}

func TestJudgeDoesNotJudgeTheCoverageDeltaAgainstABaselineThatNeverMeasuredCoverage(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 47, testTime), testTime))
	unmeasured := standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured())

	result, _, err := caseF.Judge(coverageRule(t, 40, qualitygate.WithMinDelta(0)), comparedWith(unmeasured), testTime)

	require.NoError(t, err)
	ruling := result.Rulings()[0]
	assert.True(t, ruling.Passed())
	assert.Equal(t, []numbers{{"coverage", "at_least", 47, 40, "percent", true}}, numbersOf(ruling))
}

func TestJudgeTheCoverageDeltaOfTheNextRunAgainstTheBaselineThatReplacedTheOldOne(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 47, testTime), testTime))

	result, _, err := caseF.Judge(coverageRule(t, 40, qualitygate.WithMinDelta(0)), comparedWith(coverageStanding(t, 48)), testTime)

	require.NoError(t, err)
	ruling := result.Rulings()[0]
	assert.False(t, ruling.Passed())
	assert.Equal(t, "coverage delta -1.0% (min 0.0%)", ruling.Detail())
}

func TestJudgeCarriesTheNumbersOfAPassingRuleWhosDetailIsEmpty(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 95, testTime), testTime))

	result, _, err := caseF.Judge(coverageRule(t, 90, qualitygate.WithMinDelta(0)), comparedWith(coverageStanding(t, 94)), testTime)

	require.NoError(t, err)
	ruling := result.Rulings()[0]
	assert.Empty(t, ruling.Detail())
	assert.Equal(t, []numbers{
		{"coverage", "at_least", 95, 90, "percent", true},
		{"coverage change", "at_least", 1, 0, "percent", true},
	}, numbersOf(ruling))
}

func TestJudgeCarriesTheResolvedFindingsOfAMinResolvedRule(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, nil), testTime))
	rule, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(5))
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)

	result, _, err := caseF.Judge(gate, comparedWith(fingerprintStanding("gone-1", "gone-2")), testTime)

	require.NoError(t, err)
	assert.Equal(t, []numbers{
		{"findings", "at_most", 0, 0, "count", true},
		{"resolved", "at_least", 2, 5, "count", false},
	}, numbersOf(rulingFor(result, evidence.SubtypeCodeQuality)))
}

func TestJudgeCarriesTheCountsOfAPassingCodeQualityRule(t *testing.T) {
	caseF := mustNewCaseFile(t)
	found := []finding.Finding{mustFinding(t, "pmd", "r", finding.SeverityNote, "f.go", 1, "m", mustFingerprintID(t, "fp-1"))}
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, found), testTime))
	strategy, err := qualitygate.NewCountBySeverity(0, 0, 3)
	require.NoError(t, err)
	rule, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, strategy)
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)

	result, _, err := caseF.Judge(gate, circumstances.New(), testTime)

	require.NoError(t, err)
	ruling := rulingFor(result, evidence.SubtypeCodeQuality)
	assert.True(t, ruling.Passed())
	assert.Empty(t, ruling.Detail())
	assert.Equal(t, []numbers{
		{"errors", "at_most", 0, 0, "count", true},
		{"warnings", "at_most", 0, 0, "count", true},
		{"notes", "at_most", 1, 3, "count", true},
	}, numbersOf(ruling))
}

func TestJudgeGivesNoNumbersToWhatWasNotMeasured(t *testing.T) {
	caseF := mustNewJudgeableCaseFile(t)
	unmeasured := circumstances.New().WithoutCoverage(casefilevo.CoverageNoTests)

	result, _, err := caseF.Judge(coverageRule(t, 90), unmeasured, testTime)

	require.NoError(t, err)
	assert.Empty(t, numbersOf(result.Rulings()[0]))
}

func TestJudgeGivesNoNumbersToARuleWithoutEvidence(t *testing.T) {
	caseF := mustNewJudgeableCaseFile(t)
	rule, err := qualitygate.NewRule(evidence.SubtypeSAST, qualitygate.NewZeroTolerance())
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)

	result, _, err := caseF.Judge(gate, circumstances.New(), testTime)

	require.NoError(t, err)
	assert.Empty(t, numbersOf(result.Rulings()[0]))
}
