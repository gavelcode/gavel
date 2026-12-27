package pleadingtest

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	Moment = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	Tenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func Number(tb testing.TB, value int) pleadingvo.Number {
	tb.Helper()
	number, err := pleadingvo.NewNumber(value)
	require.NoError(tb, err)
	return number
}

func Branch(tb testing.TB, value string) projectvo.Branch {
	tb.Helper()
	branch, err := projectvo.NewBranch(value)
	require.NoError(tb, err)
	return branch
}

func RunBranch(tb testing.TB, value string) pleadingvo.RunBranch {
	tb.Helper()
	branch, err := pleadingvo.NewRunBranch(value)
	require.NoError(tb, err)
	return branch
}

func Commit(tb testing.TB, value string) pleadingvo.Commit {
	tb.Helper()
	commit, err := pleadingvo.NewCommit(value)
	require.NoError(tb, err)
	return commit
}

func Proposal(tb testing.TB, title, petitioner, source, target string) pleadingvo.Proposal {
	tb.Helper()
	parsedTitle, err := pleadingvo.NewTitle(title)
	require.NoError(tb, err)
	parsedPetitioner, err := pleadingvo.NewPetitioner(petitioner)
	require.NoError(tb, err)
	proposal, err := pleadingvo.NewProposal(parsedTitle, parsedPetitioner, Branch(tb, source), Branch(tb, target))
	require.NoError(tb, err)
	return proposal
}

func Run(tb testing.TB, commit, branch string, startedAt time.Time) pleadingvo.JudgedRun {
	tb.Helper()
	return RunSeen(tb, commit, branch, startedAt, startedAt)
}

func RunSeen(tb testing.TB, commit, branch string, commitSeenAt, startedAt time.Time) pleadingvo.JudgedRun {
	tb.Helper()
	run, err := pleadingvo.NewJudgedRun(Commit(tb, commit), RunBranch(tb, branch), commitSeenAt, startedAt)
	require.NoError(tb, err)
	return run
}

func Filed(tb testing.TB, tenantID tenant.TenantID, projectID projectvo.ProjectID, number int, title string) pleadingagg.Pleading {
	tb.Helper()
	plea, err := pleadingagg.FilePleading(tenantID, projectID, Number(tb, number),
		Proposal(tb, title, "alice", "feature", "main"), Run(tb, "abc123", "feature", Moment), Moment)
	require.NoError(tb, err)
	return plea
}
