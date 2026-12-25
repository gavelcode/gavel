package casefile_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func caseFileWithFindings(t *testing.T, fingerprints ...string) *casefileagg.CaseFile {
	t.Helper()
	caseF := mustNewCaseFile(t)
	findings := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		findings = append(findings, mustFinding(t, "pmd", "r", finding.SeverityError, "a.go", 1, fingerprint, mustFingerprintID(t, fingerprint)))
	}
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, findings), testTime))
	return caseF
}

func TestJudgeKeepsWhatTheComparisonFound(t *testing.T) {
	caseF := caseFileWithFindings(t, "fp-new", "fp-kept")
	reference := fingerprintStanding("fp-kept", "fp-gone")

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	require.NotNil(t, compared)
	found, judgedWithChanges := caseF.Changes()
	require.True(t, judgedWithChanges)
	assert.Equal(t, []string{"fp-new"}, found.NewFingerprints())
	assert.Equal(t, 1, found.ExistingCount())
	assert.Equal(t, 1, found.ResolvedCount())
}

func TestJudgeReturnsTheComparisonItUsed(t *testing.T) {
	caseF := caseFileWithFindings(t, "fp-new", "fp-kept")
	reference := fingerprintStanding("fp-kept")

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	require.NotNil(t, compared)
	assert.Equal(t, 1, compared.Fingerprints().NewCount())
	assert.True(t, compared.HasPrevious())
}

func TestJudgeOfAnAbsoluteRunFindsNoChanges(t *testing.T) {
	caseF := mustNewAbsoluteCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, nil), testTime))

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(fingerprintStanding("fp-1")), testTime)

	require.NoError(t, err)
	assert.Nil(t, compared)
	_, judgedWithChanges := caseF.Changes()
	assert.False(t, judgedWithChanges)
}

func TestJudgeWithoutAStandingFindsNoChanges(t *testing.T) {
	caseF := caseFileWithFindings(t, "fp-1")

	_, compared, err := caseF.Judge(gateOf(t), circumstances.New(), testTime)

	require.NoError(t, err)
	assert.Nil(t, compared)
	_, judgedWithChanges := caseF.Changes()
	assert.False(t, judgedWithChanges)
}

func TestAnOpenCaseFileHasNoChanges(t *testing.T) {
	_, judgedWithChanges := caseFileWithFindings(t, "fp-1").Changes()

	assert.False(t, judgedWithChanges)
}

func TestAFailedJudgmentKeepsNoChanges(t *testing.T) {
	caseF := caseFileWithFindings(t, "fp-1")
	_, _, err := caseF.Judge(gateOf(t), comparedWith(fingerprintStanding("fp-1")), testTime)
	require.NoError(t, err)

	_, _, err = caseF.Judge(gateOf(t), comparedWith(fingerprintStanding()), testTime)

	require.ErrorIs(t, err, casefileagg.ErrAlreadyJudged)
	found, _ := caseF.Changes()
	assert.Zero(t, found.NewCount(), "the second judgment changed nothing")
}

func TestReconstituteReturnsTheChangesItIsGiven(t *testing.T) {
	judged := judgedResult(t)
	stored, err := changes.New([]string{"fp-new"}, 2, 1)
	require.NoError(t, err)

	caseF, err := casefileagg.ReconstituteCaseFile(casefilevo.NewCaseFileID(uuid.New()), testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, testTime, nil, &judged, &stored, false, 2)

	require.NoError(t, err)
	found, judgedWithChanges := caseF.Changes()
	require.True(t, judgedWithChanges)
	assert.Equal(t, stored, found)
}

func TestReconstituteRefusesChangesOfARunThatIsNotJudged(t *testing.T) {
	stored, err := changes.New(nil, 0, 0)
	require.NoError(t, err)

	_, err = casefileagg.ReconstituteCaseFile(casefilevo.NewCaseFileID(uuid.New()), testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, testTime, nil, nil, &stored, false, 2)

	require.ErrorIs(t, err, casefilevo.ErrInvalidCaseFile)
}

func TestReconstituteRefusesChangesOfAnAbsoluteRun(t *testing.T) {
	judged := judgedResult(t)
	stored, err := changes.New(nil, 0, 0)
	require.NoError(t, err)

	_, err = casefileagg.ReconstituteCaseFile(casefilevo.NewCaseFileID(uuid.New()), testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, testTime, nil, &judged, &stored, true, 2)

	require.ErrorIs(t, err, casefilevo.ErrInvalidCaseFile)
}

func judgedResult(t *testing.T) verdict.Result {
	t.Helper()
	caseF := mustNewJudgeableCaseFile(t)
	result, _, err := caseF.Judge(gateOf(t), circumstances.New(), testTime)
	require.NoError(t, err)
	return result
}
