package casefile_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

func openedWith(t *testing.T, startedAt time.Time, opts ...casefileagg.Option) casefileagg.CaseFile {
	t.Helper()
	opened, err := casefileagg.NewCaseFile(testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), startedAt, startedAt, opts...)
	require.NoError(t, err)
	return opened
}

func TestTheFirstRunOfACommitSawItWhenItStarted(t *testing.T) {
	opened := openedWith(t, testTime)

	assert.Equal(t, testTime, opened.CommitSeenAt())
	assert.Equal(t, testTime, opened.StartedAt())
}

func TestARunOfACommitSeenBeforeKeepsWhenItWasFirstSeen(t *testing.T) {
	seen := testTime.Add(-48 * time.Hour)

	again := openedWith(t, testTime, casefileagg.CommitFirstSeenAt(seen))

	assert.Equal(t, seen, again.CommitSeenAt())
	assert.Equal(t, testTime, again.StartedAt(), "the run still says when it really started")
}

func TestACommitIsNeverSeenAfterTheRunThatSawIt(t *testing.T) {
	later := testTime.Add(time.Hour)

	opened := openedWith(t, testTime, casefileagg.CommitFirstSeenAt(later))

	assert.Equal(t, testTime, opened.CommitSeenAt())
}

func TestAnUnknownMomentOfFirstSightingIsTheStartOfTheRun(t *testing.T) {
	opened := openedWith(t, testTime, casefileagg.CommitFirstSeenAt(time.Time{}))

	assert.Equal(t, testTime, opened.CommitSeenAt())
}

func TestTheSightingIsClampedWhenTheStartIsClampedToTheCreation(t *testing.T) {
	createdAt := testTime
	startedInTheFuture := testTime.Add(time.Hour)

	opened, err := casefileagg.NewCaseFile(testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), startedInTheFuture, createdAt)

	require.NoError(t, err)
	assert.Equal(t, createdAt, opened.StartedAt())
	assert.Equal(t, createdAt, opened.CommitSeenAt())
}

func TestAStoredCaseFileKeepsWhenItsCommitWasFirstSeen(t *testing.T) {
	seen := testTime.Add(-time.Hour)

	stored, err := casefileagg.ReconstituteCaseFile(casefilevo.NewCaseFileID(uuid.New()), testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, seen, nil, nil, nil, false, 1)

	require.NoError(t, err)
	assert.Equal(t, seen, stored.CommitSeenAt())
}

func TestAStoredCaseFileRefusesACommitSeenAfterItsStart(t *testing.T) {
	_, err := casefileagg.ReconstituteCaseFile(casefilevo.NewCaseFileID(uuid.New()), testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, testTime.Add(time.Second), nil, nil, nil, false, 1)

	require.ErrorIs(t, err, casefilevo.ErrInvalidCaseFile)
}

func TestAStoredCaseFileRefusesAnUnknownMomentOfFirstSighting(t *testing.T) {
	_, err := casefileagg.ReconstituteCaseFile(casefilevo.NewCaseFileID(uuid.New()), testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, time.Time{}, nil, nil, nil, false, 1)

	require.ErrorIs(t, err, casefilevo.ErrInvalidCaseFile)
}

func TestARunTakesTheEarlierSightingOfItsCommitAndNeverALaterOne(t *testing.T) {
	opened := openedWith(t, testTime)

	opened.TakeSightingOfItsCommit(testTime.Add(time.Hour))
	assert.Equal(t, testTime, opened.CommitSeenAt())

	opened.TakeSightingOfItsCommit(testTime.Add(-time.Hour))
	assert.Equal(t, testTime.Add(-time.Hour), opened.CommitSeenAt())

	opened.TakeSightingOfItsCommit(time.Time{})
	assert.Equal(t, testTime.Add(-time.Hour), opened.CommitSeenAt())
}
