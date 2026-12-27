package valueobjects_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func branchOf(t *testing.T, raw string) projectvo.Branch {
	t.Helper()
	branch, err := projectvo.NewBranch(raw)
	require.NoError(t, err)
	return branch
}

func proposalOf(t *testing.T, title, petitioner, source, target string) valueobjects.Proposal {
	t.Helper()
	parsedTitle, err := valueobjects.NewTitle(title)
	require.NoError(t, err)
	parsedPetitioner, err := valueobjects.NewPetitioner(petitioner)
	require.NoError(t, err)
	proposal, err := valueobjects.NewProposal(parsedTitle, parsedPetitioner, branchOf(t, source), branchOf(t, target))
	require.NoError(t, err)
	return proposal
}

func TestNewProposalKeepsWhatWasProposed(t *testing.T) {
	proposal := proposalOf(t, "Add login", "alice", "feature/login", "main")

	assert.Equal(t, "Add login", proposal.Title().String())
	assert.Equal(t, "alice", proposal.Petitioner().String())
	assert.Equal(t, "feature/login", proposal.Source().String())
	assert.Equal(t, "main", proposal.Target().String())
}

func TestNewProposalNeedsATitleAndBothBranches(t *testing.T) {
	title, err := valueobjects.NewTitle("t")
	require.NoError(t, err)

	_, err = valueobjects.NewProposal(valueobjects.Title{}, valueobjects.Petitioner{}, branchOf(t, "a"), branchOf(t, "b"))
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewProposal(title, valueobjects.Petitioner{}, projectvo.Branch{}, branchOf(t, "b"))
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewProposal(title, valueobjects.Petitioner{}, branchOf(t, "a"), projectvo.Branch{})
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
}

func TestProposalsAreEqualWhenAllTheirPartsAre(t *testing.T) {
	base := proposalOf(t, "Add login", "alice", "feature", "main")

	assert.True(t, base.Equal(proposalOf(t, "Add login", "alice", "feature", "main")))
	assert.False(t, base.Equal(proposalOf(t, "Add logout", "alice", "feature", "main")))
	assert.False(t, base.Equal(proposalOf(t, "Add login", "", "feature", "main")))
	assert.False(t, base.Equal(proposalOf(t, "Add login", "alice", "other", "main")))
	assert.False(t, base.Equal(proposalOf(t, "Add login", "alice", "feature", "develop")))
}

func runBranchOf(t *testing.T, raw string) valueobjects.RunBranch {
	t.Helper()
	branch, err := valueobjects.NewRunBranch(raw)
	require.NoError(t, err)
	return branch
}

func TestNewJudgedRunKeepsTheCommitTheBranchAndWhenItStarted(t *testing.T) {
	commit, err := valueobjects.NewCommit("abc")
	require.NoError(t, err)
	started := time.Date(2026, 5, 1, 10, 0, 0, 123456000, time.FixedZone("x", 3600))

	run, err := valueobjects.NewJudgedRun(commit, runBranchOf(t, "feature"), started)

	require.NoError(t, err)
	assert.Equal(t, "abc", run.Commit().String())
	assert.Equal(t, "feature", run.Branch().String())
	assert.True(t, started.Equal(run.StartedAt()))
	assert.Equal(t, time.UTC, run.StartedAt().Location())
}

func TestNewJudgedRunNeedsAllThree(t *testing.T) {
	commit, err := valueobjects.NewCommit("abc")
	require.NoError(t, err)

	_, err = valueobjects.NewJudgedRun(valueobjects.Commit{}, runBranchOf(t, "a"), time.Now())
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewJudgedRun(commit, valueobjects.RunBranch{}, time.Now())
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewJudgedRun(commit, runBranchOf(t, "a"), time.Time{})
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
}

func TestJudgedRunsTellWhichStartedFirst(t *testing.T) {
	commit, err := valueobjects.NewCommit("abc")
	require.NoError(t, err)
	early, err := valueobjects.NewJudgedRun(commit, runBranchOf(t, "a"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	late, err := valueobjects.NewJudgedRun(commit, runBranchOf(t, "a"), time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC))
	require.NoError(t, err)

	assert.True(t, early.StartedBefore(late))
	assert.False(t, late.StartedBefore(early))
	assert.False(t, early.StartedBefore(early))
	assert.True(t, early.Equal(early))
	assert.False(t, early.Equal(late))
}
