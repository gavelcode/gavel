package latestanalyses_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	analyses   map[string]latestanalyses.Analysis
	err        error
	calls      int
	tenantID   tenant.TenantID
	projectIDs []string
}

func (f *fakeFinder) LatestAnalyses(_ context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]latestanalyses.Analysis, error) {
	f.calls++
	f.tenantID, f.projectIDs = tenantID, projectIDs
	return f.analyses, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnIdThatIsNotAUUID(t *testing.T) {
	_, err := latestanalyses.NewQuery("", []string{uuid.NewString()})
	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)

	_, err = latestanalyses.NewQuery(testTenant, []string{"nope"})
	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { latestanalyses.NewHandler(nil) })
}

func TestExecuteAsksTheFinderOnceForEveryProject(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{analyses: map[string]latestanalyses.Analysis{
		first: {Verdict: "pass", TotalFindings: 3, SeverityCounts: map[string]int{"error": 1, "note": 2}},
	}}
	query, err := latestanalyses.NewQuery(testTenant, []string{first, second})
	require.NoError(t, err)

	result, err := latestanalyses.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, finder.calls)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, []string{first, second}, finder.projectIDs)
	assert.Equal(t, "pass", result.Analyses[first].Verdict)
	assert.Equal(t, 3, result.Analyses[first].TotalFindings)
	assert.Equal(t, map[string]int{"error": 1, "note": 2}, result.Analyses[first].SeverityCounts)
	assert.NotContains(t, result.Analyses, second)
}

func TestExecuteWithoutProjectsDoesNotAskTheFinder(t *testing.T) {
	finder := &fakeFinder{}
	query, err := latestanalyses.NewQuery(testTenant, nil)
	require.NoError(t, err)

	result, err := latestanalyses.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Zero(t, finder.calls)
	assert.Empty(t, result.Analyses)
}

func TestExecuteReportsAFailureOfTheFinder(t *testing.T) {
	cause := errors.New("connection lost")
	query, err := latestanalyses.NewQuery(testTenant, []string{uuid.NewString()})
	require.NoError(t, err)

	_, err = latestanalyses.NewHandler(&fakeFinder{err: cause}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "latest analyses")
}

func TestExecuteRejectsATenantThatIsNotAUUID(t *testing.T) {
	query, err := latestanalyses.NewQuery("nope", nil)
	require.NoError(t, err)

	_, err = latestanalyses.NewHandler(&fakeFinder{}).Execute(context.Background(), query)

	require.Error(t, err)
}
