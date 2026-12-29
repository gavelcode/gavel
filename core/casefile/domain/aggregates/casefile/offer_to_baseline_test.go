package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func TestACaseFileThatWasNotJudgedOffersNothingToTheBaseline(t *testing.T) {
	caseF := mustNewCaseFile(t)

	_, offered, err := caseF.OfferToTheBaseline(nil)

	require.ErrorIs(t, err, casefileagg.ErrNotJudged)
	assert.False(t, offered)
}

func TestACaseFileOfTheWholeProjectOffersWhatItSawAndWhenItsCommitWasSeen(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().WithTests(casefilevo.TestsPassed))
	judged, _ := caseF.Verdict()

	given, offered, err := caseF.OfferToTheBaseline(nil)

	require.NoError(t, err)
	require.True(t, offered)
	assert.Equal(t, judged.Outcome(), given.Result().Outcome())
	assert.True(t, caseF.CommitSeenAt().Equal(given.CommitSeenAt()))
}

func TestAnAbsoluteCaseFileOffersNothingToTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New())
	judged, _ := caseF.Verdict()
	absolute, err := casefileagg.ReconstituteCaseFile(caseF.ID(), caseF.TenantID(), caseF.ProjectID(), caseF.CommitSHA(), caseF.Branch(), caseF.StartedAt(), caseF.CommitSeenAt(), caseF.Evidences(), &judged, nil, true, 2)
	require.NoError(t, err)

	_, offered, err := absolute.OfferToTheBaseline(nil)

	require.NoError(t, err)
	assert.False(t, offered)
}

func TestACaseFileOverPartOfTheProjectOffersNothingToTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().OverPartOfTheProject())

	_, offered, err := caseF.OfferToTheBaseline(nil)

	require.NoError(t, err)
	assert.False(t, offered)
}

func TestACaseFileWhoseAnalysisDidNotCompleteOffersNothingToTheBaseline(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "pmd", testTime, nil), testTime))
	failed := mustFailure(t, "golangci-lint", "compilation errors prevented analysis")
	require.NoError(t, caseF.AddEvidence(mustToolExecutionEvidence(t, "golangci-lint", testTime, []toolexecution.Failure{failed}), testTime))
	_, _, err := caseF.Judge(mustQualityGate(t, qualitygate.NewZeroTolerance()), circumstances.New(), testTime)
	require.NoError(t, err)

	_, offered, err := caseF.OfferToTheBaseline(nil)

	require.NoError(t, err)
	assert.False(t, offered)
}

func TestACaseFileThatMeasuredCoverageOffersItWithItsFiles(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 80, testTime), testTime))
	_, _, err := caseF.Judge(gateOf(t), circumstances.New().WithTests(casefilevo.TestsPassed), testTime)
	require.NoError(t, err)
	files := []standing.FileCoverage{}

	given, offered, err := caseF.OfferToTheBaseline(files)

	require.NoError(t, err)
	require.True(t, offered)
	percent, measured := given.Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 80.0, percent, 0.001)
}

func TestACaseFileWhoseCoverageMayNotBecomeTheBaselineOffersTheRestWithoutIt(t *testing.T) {
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 80, testTime), testTime))
	_, _, err := caseF.Judge(gateOf(t), circumstances.New().WithTests(casefilevo.TestsFailed), testTime)
	require.NoError(t, err)

	given, offered, err := caseF.OfferToTheBaseline(nil)

	require.NoError(t, err)
	require.True(t, offered)
	_, measured := given.Standing().Coverage().Percent()
	assert.False(t, measured)
}

func TestACaseFileThatMeasuredCoverageOverAScopeOffersItWithTheScope(t *testing.T) {
	caseF := caseFileLookingAt(t, scopeOf(t, "//backend/..."))
	require.NoError(t, caseF.AddEvidence(mustCoverageEvidence(t, 100, 80, testTime), testTime))
	_, _, err := caseF.Judge(gateOf(t), circumstances.New().WithTests(casefilevo.TestsPassed), testTime)
	require.NoError(t, err)

	given, offered, err := caseF.OfferToTheBaseline([]standing.FileCoverage{})

	require.NoError(t, err)
	require.True(t, offered)
	scope, scoped := given.Standing().Coverage().Scope()
	require.True(t, scoped, "the coverage that becomes the baseline must say what it measured")
	assert.Equal(t, "//backend/...", scope.Pattern().String())
}
