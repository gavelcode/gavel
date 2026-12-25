package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func wholeProjectWithNothingLeft(t *testing.T) *casefile.CaseFile {
	t.Helper()
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, nil), testTime))
	require.NoError(t, caseF.AddEvidence(mustArchitectureEvidence(t), testTime))
	return caseF
}

func referenceWithOldFindingsAndViolations() standing.Standing {
	return standing.New(casefiletest.KnownFindings([]string{"fp-1", "fp-2", "fp-3"}), standing.KnownViolations([]string{"v-1", "v-2"}), standing.Unmeasured())
}

func TestComparedWithCountsWhatAWholeCompleteRunResolved(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	reference := referenceWithOldFindingsAndViolations()

	compared, err := caseF.ComparedWith(reference, comparedWith(reference))

	require.NoError(t, err)
	assert.Equal(t, 3, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Equal(t, 2, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Equal(t, 3, compared.Fingerprints().ResolvedCount())
}

func TestComparedWithCountsNothingResolvedOverPartOfTheProject(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	reference := referenceWithOldFindingsAndViolations()

	compared, err := caseF.ComparedWith(reference, comparedWith(reference).OverPartOfTheProject())

	require.NoError(t, err)
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	violations, evaluated := compared.Violations()
	assert.True(t, evaluated)
	assert.Zero(t, violations.ResolvedCount())
}

func TestComparedWithCountsNothingResolvedWhenTheAnalysisDidNotComplete(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	require.NoError(t, caseF.AddEvidence(mustToolExecutionEvidence(t, "golangci-lint", testTime, []toolexecution.Failure{mustFailure(t, "golangci-lint", "build failed")}), testTime))
	reference := referenceWithOldFindingsAndViolations()

	compared, err := caseF.ComparedWith(reference, comparedWith(reference))

	require.NoError(t, err)
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	violations, _ := compared.Violations()
	assert.Zero(t, violations.ResolvedCount())
}

func TestComparedWithCountsNewOnesWhateverTheScopeOfTheRun(t *testing.T) {
	added := mustFinding(t, "pmd", "r", finding.SeverityError, "a.go", 1, "added", mustFingerprintID(t, "fp-added"))
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, []finding.Finding{added}), testTime))
	reference := fingerprintStanding("fp-1")

	partial, err := caseF.ComparedWith(reference, comparedWith(reference).OverPartOfTheProject())

	require.NoError(t, err)
	assert.Equal(t, 1, partial.Fingerprints().NewCount())
	assert.Equal(t, 1, partial.Fingerprints().NewCount())
}

func TestJudgeDoesNotEvaluateMinResolvedOverPartOfTheProject(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	reference := referenceWithOldFindingsAndViolations()
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(2)))

	verdictOf, _, err := caseF.Judge(gate, comparedWith(reference).OverPartOfTheProject(), testTime)

	require.NoError(t, err)
	ruling := rulingFor(verdictOf, evidence.SubtypeCodeQuality)
	assert.True(t, ruling.Passed(), ruling.Detail())
	for _, condition := range ruling.Conditions() {
		assert.NotEqual(t, "resolved", condition.Name())
	}
}

func TestJudgeCountsNoResolvedWhenTheAnalysisDidNotComplete(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	require.NoError(t, caseF.AddEvidence(mustToolExecutionEvidence(t, "golangci-lint", testTime, []toolexecution.Failure{mustFailure(t, "golangci-lint", "build failed")}), testTime))
	reference := referenceWithOldFindingsAndViolations()
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(2)))

	verdictOf, _, err := caseF.Judge(gate, comparedWith(reference), testTime)

	require.NoError(t, err)
	ruling := rulingFor(verdictOf, evidence.SubtypeCodeQuality)
	assert.False(t, ruling.Passed())
	assert.Equal(t, "resolved 0 (min 2)", ruling.Detail())
}

func TestJudgeKeepsEvaluatingMinResolvedOnAWholeCompleteRun(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	reference := referenceWithOldFindingsAndViolations()
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(2)))

	verdictOf, _, err := caseF.Judge(gate, comparedWith(reference), testTime)

	require.NoError(t, err)
	assert.True(t, rulingFor(verdictOf, evidence.SubtypeCodeQuality).Passed())
}

func TestComparedWithCountsNothingResolvedWhenAToolOnlyAnalysedPart(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	require.NoError(t, caseF.AddEvidence(mustToolExecutionEvidence(t, "ErrorProne", testTime, []toolexecution.Failure{mustDegradedFailure(t, "ErrorProne", "analysed 3 of 5 targets")}), testTime))
	reference := referenceWithOldFindingsAndViolations()

	compared, err := caseF.ComparedWith(reference, comparedWith(reference))

	require.NoError(t, err)
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
}

func TestJudgeFailsMinResolvedWhenAToolOnlyAnalysedPartButKeepsTheToolRulingPassing(t *testing.T) {
	caseF := wholeProjectWithNothingLeft(t)
	require.NoError(t, caseF.AddEvidence(mustToolExecutionEvidence(t, "ErrorProne", testTime, []toolexecution.Failure{mustDegradedFailure(t, "ErrorProne", "analysed 3 of 5 targets")}), testTime))
	reference := referenceWithOldFindingsAndViolations()
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(2)))

	verdictOf, _, err := caseF.Judge(gate, comparedWith(reference), testTime)

	require.NoError(t, err)
	assert.Equal(t, "resolved 0 (min 2)", rulingFor(verdictOf, evidence.SubtypeCodeQuality).Detail())
	assert.True(t, rulingFor(verdictOf, evidence.SubtypeToolExecution).Passed())
}
