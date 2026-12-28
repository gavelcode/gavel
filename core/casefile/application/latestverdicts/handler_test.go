package latestverdicts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant = "22222222-2222-2222-2222-222222222222"
	projectOne = "33333333-3333-3333-3333-333333333331"
	projectTwo = "33333333-3333-3333-3333-333333333332"
)

func projectIDOf(t *testing.T, raw string) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(raw)
	require.NoError(t, err)
	return id
}

type fakeFinder struct {
	verdicts    map[latestverdicts.ProjectCommit]latestverdicts.Verdict
	err         error
	calls       int
	tenantID    tenant.TenantID
	commits     []latestverdicts.ProjectCommit
	withRulings bool
}

func (f *fakeFinder) LatestVerdicts(_ context.Context, tenantID tenant.TenantID, commits []latestverdicts.ProjectCommit, withRulings bool) (map[latestverdicts.ProjectCommit]latestverdicts.Verdict, error) {
	f.calls++
	f.tenantID, f.commits, f.withRulings = tenantID, commits, withRulings
	return f.verdicts, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndIncompleteCommits(t *testing.T) {
	_, err := latestverdicts.NewQuery("", []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c", Branch: "main"}}, false)
	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)

	_, err = latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: " ", CommitSHA: "c", Branch: "main"}}, false)
	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)

	_, err = latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: ""}}, false)
	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func branchOf(t *testing.T, raw string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(raw)
	require.NoError(t, err)
	return branch
}

func TestNewQueryRefusesACommitWithoutABranchAndSaysWhy(t *testing.T) {
	_, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c", Branch: " "}}, false)

	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "branch")
}

func TestNewQueryKeepsApartTheSameCommitOnTwoBranches(t *testing.T) {
	query, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{
		{ProjectID: projectOne, CommitSHA: "c", Branch: "main"}, {ProjectID: projectOne, CommitSHA: "c", Branch: "feature"}, {ProjectID: projectOne, CommitSHA: "c", Branch: "main"},
	}, false)

	require.NoError(t, err)
	assert.Len(t, query.Commits(), 2)
}

func TestNewQueryRefusesAProjectThatIsNotAnIdAndSaysWhich(t *testing.T) {
	_, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c", Branch: "main"}, {ProjectID: "p-1", CommitSHA: "c", Branch: "main"}}, false)

	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Contains(t, err.Error(), `"p-1"`)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { latestverdicts.NewHandler(nil) })
}

func TestExecuteAsksTheFinderOnceWithTheDistinctCommits(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: projectIDOf(t, projectOne), CommitSHA: "sha-1", Branch: branchOf(t, "main")}
	second := latestverdicts.ProjectCommit{ProjectID: projectIDOf(t, projectTwo), CommitSHA: "sha-1", Branch: branchOf(t, "main")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "pass", CaseFileID: "run-1", Rulings: []latestverdicts.Ruling{{Subtype: "coverage", State: "passed", Detail: "85% coverage"}}},
	}}
	handler := latestverdicts.NewHandler(finder)
	query, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "sha-1", Branch: "main"}, {ProjectID: projectOne, CommitSHA: "sha-1", Branch: "main"}, {ProjectID: projectTwo, CommitSHA: "sha-1", Branch: "main"}}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, finder.calls)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, []latestverdicts.ProjectCommit{commit, second}, finder.commits)
	assert.True(t, finder.withRulings)
	assert.Equal(t, "pass", result.Verdicts[commit].Outcome)
	assert.Equal(t, "coverage", result.Verdicts[commit].Rulings[0].Subtype)
	assert.Equal(t, "passed", result.Verdicts[commit].Rulings[0].State)
	assert.Equal(t, "run-1", result.Verdicts[commit].CaseFileID)
}

func TestExecuteWithoutCommitsDoesNotAskTheFinder(t *testing.T) {
	finder := &fakeFinder{}
	handler := latestverdicts.NewHandler(finder)
	query, err := latestverdicts.NewQuery(testTenant, nil, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Zero(t, finder.calls)
	assert.Empty(t, result.Verdicts)
}

func TestExecuteReportsAFailureOfTheFinder(t *testing.T) {
	cause := errors.New("connection lost")
	handler := latestverdicts.NewHandler(&fakeFinder{err: cause})
	query, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c", Branch: "main"}}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "latest verdicts")
}

func TestResultAnswersTheVerdictOfOneCommitOnOneBranchByPlainText(t *testing.T) {
	feature, err := casefilevo.NewBranch("feature")
	require.NoError(t, err)
	result := latestverdicts.Result{Verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		{ProjectID: projectIDOf(t, projectOne), CommitSHA: "abc", Branch: feature}: {CaseFileID: "cf-1", Outcome: "pass"},
	}}

	found, ok := result.Of(projectIDOf(t, projectOne), "abc", "feature")
	_, onOtherBranch := result.Of(projectIDOf(t, projectOne), "abc", "main")
	_, onOtherProject := result.Of(projectIDOf(t, projectTwo), "abc", "feature")
	_, unreadable := result.Of(projectIDOf(t, projectOne), "abc", "fea\nture")

	assert.True(t, ok)
	assert.Equal(t, "cf-1", found.CaseFileID)
	assert.False(t, onOtherBranch)
	assert.False(t, onOtherProject)
	assert.False(t, unreadable)
}
