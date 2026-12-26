package latestverdicts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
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
	_, err := latestverdicts.NewQuery("", []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c"}}, false)
	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)

	_, err = latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: " ", CommitSHA: "c"}}, false)
	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)

	_, err = latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: ""}}, false)
	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewQueryRefusesAProjectThatIsNotAnIdAndSaysWhich(t *testing.T) {
	_, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c"}, {ProjectID: "p-1", CommitSHA: "c"}}, false)

	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Contains(t, err.Error(), `"p-1"`)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { latestverdicts.NewHandler(nil) })
}

func TestExecuteAsksTheFinderOnceWithTheDistinctCommits(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: projectIDOf(t, projectOne), CommitSHA: "sha-1"}
	second := latestverdicts.ProjectCommit{ProjectID: projectIDOf(t, projectTwo), CommitSHA: "sha-1"}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "pass", Rulings: []latestverdicts.Ruling{{Subtype: "coverage", Passed: true, Detail: "85% coverage"}}},
	}}
	handler := latestverdicts.NewHandler(finder)
	query, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "sha-1"}, {ProjectID: projectOne, CommitSHA: "sha-1"}, {ProjectID: projectTwo, CommitSHA: "sha-1"}}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, finder.calls)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, []latestverdicts.ProjectCommit{commit, second}, finder.commits)
	assert.True(t, finder.withRulings)
	assert.Equal(t, "pass", result.Verdicts[commit].Outcome)
	assert.Equal(t, "coverage", result.Verdicts[commit].Rulings[0].Subtype)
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
	query, err := latestverdicts.NewQuery(testTenant, []latestverdicts.AskedCommit{{ProjectID: projectOne, CommitSHA: "c"}}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "latest verdicts")
}
