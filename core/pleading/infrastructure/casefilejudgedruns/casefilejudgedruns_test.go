package casefilejudgedruns_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefilejudgedruns"
	"github.com/usegavel/gavel/core/pleading/pleadingtest"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeFinder struct {
	verdicts    map[latestverdicts.ProjectCommit]latestverdicts.Verdict
	err         error
	commits     []latestverdicts.ProjectCommit
	withRulings bool
}

func (f *fakeFinder) LatestVerdicts(_ context.Context, _ tenant.TenantID, commits []latestverdicts.ProjectCommit, withRulings bool) (map[latestverdicts.ProjectCommit]latestverdicts.Verdict, error) {
	f.commits, f.withRulings = commits, withRulings
	return f.verdicts, f.err
}

func asked(t *testing.T, project projectvo.ProjectID, commit, branch string) latestverdicts.ProjectCommit {
	t.Helper()
	parsed, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	return latestverdicts.ProjectCommit{ProjectID: project, CommitSHA: commit, Branch: parsed}
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { casefilejudgedruns.New(nil) })
}

func TestJudgedRunOfAnswersTheCommitTheBranchWhenItWasSeenAndWhenTheRunStarted(t *testing.T) {
	project := projectvo.NewProjectID(uuid.New())
	seen := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	started := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		asked(t, project, "abc", "feature"): {CaseFileID: "run-1", Outcome: "pass", StartedAt: started, CommitSeenAt: seen},
	}}
	resolver := casefilejudgedruns.New(latestverdicts.NewHandler(finder))

	run, judged, err := resolver.JudgedRunOf(t.Context(), pleadingtest.Tenant, project, pleadingtest.Commit(t, "abc"), pleadingtest.RunBranch(t, "feature"))

	require.NoError(t, err)
	require.True(t, judged)
	assert.Equal(t, "abc", run.Commit().String())
	assert.Equal(t, "feature", run.Branch().String())
	assert.True(t, seen.Equal(run.CommitSeenAt()))
	assert.True(t, started.Equal(run.StartedAt()))
	assert.Equal(t, []latestverdicts.ProjectCommit{asked(t, project, "abc", "feature")}, finder.commits)
	assert.False(t, finder.withRulings)
}

func TestJudgedRunOfSaysThereIsNoneWhenTheCaseFileContextKnowsNoJudgedRun(t *testing.T) {
	project := projectvo.NewProjectID(uuid.New())
	resolver := casefilejudgedruns.New(latestverdicts.NewHandler(&fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		asked(t, project, "abc", "feature"): {},
	}}))

	_, judged, err := resolver.JudgedRunOf(t.Context(), pleadingtest.Tenant, project, pleadingtest.Commit(t, "abc"), pleadingtest.RunBranch(t, "feature"))
	require.NoError(t, err)
	assert.False(t, judged)

	_, judged, err = resolver.JudgedRunOf(t.Context(), pleadingtest.Tenant, project, pleadingtest.Commit(t, "other"), pleadingtest.RunBranch(t, "feature"))
	require.NoError(t, err)
	assert.False(t, judged)
}

func TestJudgedRunOfReportsAFailureOfTheCaseFileContext(t *testing.T) {
	cause := errors.New("down")
	resolver := casefilejudgedruns.New(latestverdicts.NewHandler(&fakeFinder{err: cause}))

	_, _, err := resolver.JudgedRunOf(t.Context(), pleadingtest.Tenant, projectvo.NewProjectID(uuid.New()), pleadingtest.Commit(t, "abc"), pleadingtest.RunBranch(t, "feature"))

	require.ErrorIs(t, err, cause)
}

func TestJudgedRunOfSaysTheStoredRunCannotBeReadWhenItsTimesAreRefusedByTheDomain(t *testing.T) {
	project := projectvo.NewProjectID(uuid.New())
	resolver := casefilejudgedruns.New(latestverdicts.NewHandler(&fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		asked(t, project, "abc", "feature"): {CaseFileID: "run-1", Outcome: "pass"},
	}}))

	_, _, err := resolver.JudgedRunOf(t.Context(), pleadingtest.Tenant, project, pleadingtest.Commit(t, "abc"), pleadingtest.RunBranch(t, "feature"))

	var unreadable database.UnreadableError
	require.ErrorAs(t, err, &unreadable)
	assert.Equal(t, failure.Internal, failure.Of(err))
}
