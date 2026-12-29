package aggregates_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTime   = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func branchOf(t *testing.T, raw string) projectvo.Branch {
	t.Helper()
	branch, err := projectvo.NewBranch(raw)
	require.NoError(t, err)
	return branch
}

func numberOf(t *testing.T, raw int) pleadingvo.Number {
	t.Helper()
	number, err := pleadingvo.NewNumber(raw)
	require.NoError(t, err)
	return number
}

func proposalOf(t *testing.T, title string) pleadingvo.Proposal {
	t.Helper()
	parsed, err := pleadingvo.NewTitle(title)
	require.NoError(t, err)
	petitioner, err := pleadingvo.NewPetitioner("alice")
	require.NoError(t, err)
	proposal, err := pleadingvo.NewProposal(parsed, petitioner, branchOf(t, "feature"), branchOf(t, "main"))
	require.NoError(t, err)
	return proposal
}

func runOf(t *testing.T, commit string, startedAt time.Time) pleadingvo.JudgedRun {
	t.Helper()
	parsed, err := pleadingvo.NewCommit(commit)
	require.NoError(t, err)
	run, err := pleadingvo.NewJudgedRun(parsed, runBranchOf(t, "feature"), startedAt, startedAt)
	require.NoError(t, err)
	return run
}

func runSeenOf(t *testing.T, commit string, seenAt, startedAt time.Time) pleadingvo.JudgedRun {
	t.Helper()
	parsed, err := pleadingvo.NewCommit(commit)
	require.NoError(t, err)
	run, err := pleadingvo.NewJudgedRun(parsed, runBranchOf(t, "feature"), seenAt, startedAt)
	require.NoError(t, err)
	return run
}

func filed(t *testing.T) pleadingagg.Pleading {
	t.Helper()
	plea, err := pleadingagg.FilePleading(testTenant, projectvo.NewProjectID(uuid.New()), numberOf(t, 42), proposalOf(t, "Add login"), runOf(t, "abc", testTime), testTime)
	require.NoError(t, err)
	return plea
}

func TestFilePleadingKeepsWhatWasFiledAndSaysSo(t *testing.T) {
	projectID := projectvo.NewProjectID(uuid.New())

	plea, err := pleadingagg.FilePleading(testTenant, projectID, numberOf(t, 42), proposalOf(t, "Add login"), runOf(t, "abc", testTime), testTime)

	require.NoError(t, err)
	assert.False(t, plea.ID().Equal(pleadingvo.PleadingID{}))
	assert.True(t, testTenant.Equal(plea.TenantID()))
	assert.True(t, projectID.Equal(plea.ProjectID()))
	assert.Equal(t, 42, plea.Number().Int())
	assert.Equal(t, "Add login", plea.Proposal().Title().String())
	assert.Equal(t, "abc", plea.Run().Commit().String())
	assert.Equal(t, testTime, plea.FiledAt())
	assert.Equal(t, testTime, plea.AmendedAt())
	assert.Zero(t, plea.Version())
	events := plea.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(pleadingagg.Filed)
	require.True(t, ok)
	assert.True(t, plea.ID().Equal(evt.PleadingID()))
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.Equal(t, pleadingagg.EventNameFiled, evt.EventName())
}

func TestFilePleadingRefusesWhatIsMissing(t *testing.T) {
	projectID := projectvo.NewProjectID(uuid.New())
	proposal, run, number := proposalOf(t, "t"), runOf(t, "abc", testTime), numberOf(t, 1)

	tests := []struct {
		name string
		file func() (pleadingagg.Pleading, error)
	}{
		{"zero tenant", func() (pleadingagg.Pleading, error) {
			return pleadingagg.FilePleading(tenant.TenantID{}, projectID, number, proposal, run, testTime)
		}},
		{"zero project", func() (pleadingagg.Pleading, error) {
			return pleadingagg.FilePleading(testTenant, projectvo.ProjectID{}, number, proposal, run, testTime)
		}},
		{"zero number", func() (pleadingagg.Pleading, error) {
			return pleadingagg.FilePleading(testTenant, projectID, pleadingvo.Number{}, proposal, run, testTime)
		}},
		{"zero proposal", func() (pleadingagg.Pleading, error) {
			return pleadingagg.FilePleading(testTenant, projectID, number, pleadingvo.Proposal{}, run, testTime)
		}},
		{"zero run", func() (pleadingagg.Pleading, error) {
			return pleadingagg.FilePleading(testTenant, projectID, number, proposal, pleadingvo.JudgedRun{}, testTime)
		}},
		{"zero time", func() (pleadingagg.Pleading, error) {
			return pleadingagg.FilePleading(testTenant, projectID, number, proposal, run, time.Time{})
		}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := tcase.file()
			require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
		})
	}
}

func TestFilePleadingGeneratesUniqueIDs(t *testing.T) {
	assert.False(t, filed(t).ID().Equal(filed(t).ID()))
}

func TestAmendTakesTheNewProposalAndRunAndSaysItChanged(t *testing.T) {
	plea := filed(t)
	plea.ClearEvents()
	later := testTime.Add(time.Minute)

	changed, err := plea.Amend(proposalOf(t, "Add login v2"), runOf(t, "def", later), later.Add(time.Second))

	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "Add login v2", plea.Proposal().Title().String())
	assert.Equal(t, "def", plea.Run().Commit().String())
	assert.Equal(t, testTime, plea.FiledAt())
	assert.Equal(t, later.Add(time.Second), plea.AmendedAt())
	events := plea.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(pleadingagg.Amended)
	require.True(t, ok)
	assert.Equal(t, pleadingagg.EventNameAmended, evt.EventName())
	assert.True(t, plea.ID().Equal(evt.PleadingID()))
}

func proposalWithoutPetitioner(t *testing.T, title string) pleadingvo.Proposal {
	t.Helper()
	parsed, err := pleadingvo.NewTitle(title)
	require.NoError(t, err)
	proposal, err := pleadingvo.NewProposal(parsed, pleadingvo.Petitioner{}, branchOf(t, "feature"), branchOf(t, "main"))
	require.NoError(t, err)
	return proposal
}

func TestAmendWithoutPetitionerKeepsTheOneThatWasKnown(t *testing.T) {
	plea := filed(t)
	plea.ClearEvents()
	later := testTime.Add(time.Minute)

	changed, err := plea.Amend(proposalWithoutPetitioner(t, "Add login v2"), runOf(t, "def", later), later.Add(time.Second))

	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "Add login v2", plea.Proposal().Title().String())
	assert.Equal(t, "alice", plea.Proposal().Petitioner().String())
}

func TestAmendThatOnlyLacksThePetitionerChangesNothing(t *testing.T) {
	plea := filed(t)
	plea.ClearEvents()

	changed, err := plea.Amend(proposalWithoutPetitioner(t, "Add login"), runOf(t, "abc", testTime), testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Empty(t, plea.Events())
}

func TestAmendWithTheSameProposalAndRunChangesNothing(t *testing.T) {
	plea := filed(t)
	plea.ClearEvents()

	changed, err := plea.Amend(proposalOf(t, "Add login"), runOf(t, "abc", testTime), testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, testTime, plea.AmendedAt())
	assert.Empty(t, plea.Events())
}

func TestAmendWithARunThatStartedBeforeTheOneItStandsOnChangesNothing(t *testing.T) {
	plea := filed(t)
	plea.ClearEvents()

	changed, err := plea.Amend(proposalOf(t, "Stale push"), runOf(t, "old", testTime.Add(-time.Minute)), testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, "Add login", plea.Proposal().Title().String())
	assert.Equal(t, "abc", plea.Run().Commit().String())
	assert.Empty(t, plea.Events())
}

func TestAmendWithAnotherRunOfAnOlderCommitStartedLaterChangesNothing(t *testing.T) {
	plea, err := pleadingagg.FilePleading(testTenant, projectvo.NewProjectID(uuid.New()), numberOf(t, 42), proposalOf(t, "Add login"), runSeenOf(t, "newest", testTime.Add(time.Hour), testTime.Add(time.Hour)), testTime)
	require.NoError(t, err)
	plea.ClearEvents()

	changed, err := plea.Amend(proposalOf(t, "Older commit again"), runSeenOf(t, "oldest", testTime, testTime.Add(2*time.Hour)), testTime.Add(3*time.Hour))

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, "newest", plea.Run().Commit().String())
	assert.Equal(t, "Add login", plea.Proposal().Title().String())
	assert.Empty(t, plea.Events())
}

func TestAmendWithTheSameCommitJudgedAgainLaterTakesTheNewRun(t *testing.T) {
	plea := filed(t)
	plea.ClearEvents()

	changed, err := plea.Amend(proposalOf(t, "Add login"), runSeenOf(t, "abc", testTime, testTime.Add(time.Hour)), testTime.Add(2*time.Hour))

	require.NoError(t, err)
	assert.True(t, changed)
	assert.True(t, testTime.Add(time.Hour).Equal(plea.Run().StartedAt()))
}

func TestAmendOfTwoCommitsSeenAtTheSameMomentEndsOnTheSameRunWhateverTheOrder(t *testing.T) {
	first := runSeenOf(t, "aaa", testTime, testTime)
	second := runSeenOf(t, "bbb", testTime, testTime)
	ends := func(filedWith, amendedWith pleadingvo.JudgedRun) string {
		plea, err := pleadingagg.FilePleading(testTenant, projectvo.NewProjectID(uuid.New()), numberOf(t, 42), proposalOf(t, "Add login"), filedWith, testTime)
		require.NoError(t, err)
		_, err = plea.Amend(proposalOf(t, "Add login"), amendedWith, testTime.Add(time.Hour))
		require.NoError(t, err)
		return plea.Run().Commit().String()
	}

	assert.Equal(t, ends(first, second), ends(second, first))
}

func TestAmendWithARunThatStartedAtTheSameMomentTakesIt(t *testing.T) {
	plea := filed(t)

	changed, err := plea.Amend(proposalOf(t, "Add login"), runOf(t, "def", testTime), testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "def", plea.Run().Commit().String())
}

func TestAmendRefusesWhatIsMissing(t *testing.T) {
	plea := filed(t)

	_, err := plea.Amend(pleadingvo.Proposal{}, runOf(t, "def", testTime), testTime)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
	_, err = plea.Amend(proposalOf(t, "x"), pleadingvo.JudgedRun{}, testTime)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
	_, err = plea.Amend(proposalOf(t, "x"), runOf(t, "def", testTime), time.Time{})
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
}

func TestReconstitutePleadingKeepsWhatWasStoredAndRecordsNoEvent(t *testing.T) {
	pleadingID := pleadingvo.NewPleadingID(uuid.New())
	projectID := projectvo.NewProjectID(uuid.New())

	plea, err := pleadingagg.ReconstitutePleading(pleadingID, testTenant, projectID, numberOf(t, 3), proposalOf(t, "t"), runOf(t, "abc", testTime), testTime, testTime.Add(time.Hour), 4)

	require.NoError(t, err)
	assert.True(t, pleadingID.Equal(plea.ID()))
	assert.Equal(t, 4, plea.Version())
	assert.Equal(t, testTime.Add(time.Hour), plea.AmendedAt())
	assert.Empty(t, plea.Events())
}

func TestReconstitutePleadingRefusesWhatCannotHaveBeenStored(t *testing.T) {
	pleadingID := pleadingvo.NewPleadingID(uuid.New())
	projectID := projectvo.NewProjectID(uuid.New())
	number, proposal, run := numberOf(t, 3), proposalOf(t, "t"), runOf(t, "abc", testTime)

	_, err := pleadingagg.ReconstitutePleading(pleadingID, testTenant, projectID, number, proposal, run, testTime, testTime, 0)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
	_, err = pleadingagg.ReconstitutePleading(pleadingvo.PleadingID{}, testTenant, projectID, number, proposal, run, testTime, testTime, 1)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
	_, err = pleadingagg.ReconstitutePleading(pleadingID, tenant.TenantID{}, projectID, number, proposal, run, testTime, testTime, 1)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
	_, err = pleadingagg.ReconstitutePleading(pleadingID, testTenant, projectID, number, proposal, run, testTime, testTime.Add(-time.Second), 1)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
	_, err = pleadingagg.ReconstitutePleading(pleadingID, testTenant, projectID, number, pleadingvo.Proposal{}, run, testTime, testTime, 1)
	require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
}

func runBranchOf(t *testing.T, raw string) pleadingvo.RunBranch {
	t.Helper()
	branch, err := pleadingvo.NewRunBranch(raw)
	require.NoError(t, err)
	return branch
}

func TestAmendNeverGoesBackInTimeWhenTheClockOfAnotherServerIsBehind(t *testing.T) {
	plea := filed(t)
	later := testTime.Add(time.Hour)
	_, err := plea.Amend(proposalOf(t, "Add login v2"), runOf(t, "def", later), later)
	require.NoError(t, err)

	changed, err := plea.Amend(proposalOf(t, "Add login v3"), runOf(t, "ghi", later.Add(time.Minute)), later.Add(-time.Second))

	require.NoError(t, err)
	require.True(t, changed)
	assert.Equal(t, later, plea.AmendedAt(), "the later of the two moments is kept")
	_, err = pleadingagg.ReconstitutePleading(plea.ID(), plea.TenantID(), plea.ProjectID(), plea.Number(), plea.Proposal(), plea.Run(), plea.FiledAt(), plea.AmendedAt(), 1)
	require.NoError(t, err, "what was stored can be read back")
}

func TestAmendBeforeTheMomentItWasFiledKeepsTheMomentItWasFiled(t *testing.T) {
	plea := filed(t)

	_, err := plea.Amend(proposalOf(t, "Add login v2"), runOf(t, "def", testTime.Add(time.Minute)), testTime.Add(-time.Hour))

	require.NoError(t, err)
	assert.Equal(t, testTime, plea.AmendedAt())
}
