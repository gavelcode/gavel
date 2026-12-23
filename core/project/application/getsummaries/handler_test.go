package getsummaries_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/application/list"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	summaries []list.ProjectSummary
	err       error
	calls     [][]string
}

func (f *fakeFinder) SummariesOf(_ context.Context, _ tenant.TenantID, projectIDs []string) ([]list.ProjectSummary, error) {
	f.calls = append(f.calls, projectIDs)
	return f.summaries, f.err
}

type fakeAnalyses struct {
	byProject map[string]latestanalysis.Analysis
	err       error
	calls     int
}

func (f *fakeAnalyses) OfProjects(_ context.Context, _ tenant.TenantID, _ []string) (map[string]latestanalysis.Analysis, error) {
	f.calls++
	return f.byProject, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnIdThatIsNotAUUID(t *testing.T) {
	_, err := getsummaries.NewQuery("", nil)
	require.ErrorIs(t, err, getsummaries.ErrInvalidQuery)

	_, err = getsummaries.NewQuery(testTenant, []string{"not-a-uuid"})
	require.ErrorIs(t, err, getsummaries.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getsummaries.NewHandler(nil, &fakeAnalyses{}) })
	assert.Panics(t, func() { getsummaries.NewHandler(&fakeFinder{}, nil) })
}

func TestExecuteCompletesEverySummaryWithItsLatestAnalysisInOneCall(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{summaries: []list.ProjectSummary{
		{ID: first, Key: "core", Name: "Core"},
		{ID: second, Key: "web", Name: "Web"},
	}}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		first: {Verdict: "pass", TotalFindings: 2},
	}}
	query, err := getsummaries.NewQuery(testTenant, []string{first, second})
	require.NoError(t, err)

	result, err := getsummaries.NewHandler(finder, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Summaries, 2)
	assert.Equal(t, "pass", result.Summaries[0].LatestVerdict)
	assert.Equal(t, 2, result.Summaries[0].TotalFindings)
	assert.Empty(t, result.Summaries[1].LatestVerdict)
	assert.Equal(t, [][]string{{first, second}}, finder.calls)
	assert.Equal(t, 1, analyses.calls)
}

func TestExecuteDoesNotAskWhenThereAreNoIds(t *testing.T) {
	finder := &fakeFinder{}
	analyses := &fakeAnalyses{}
	query, err := getsummaries.NewQuery(testTenant, nil)
	require.NoError(t, err)

	result, err := getsummaries.NewHandler(finder, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Summaries)
	assert.Empty(t, finder.calls)
	assert.Zero(t, analyses.calls)
}

func TestExecuteSaysWhichStepFailed(t *testing.T) {
	projectID := uuid.NewString()
	query, err := getsummaries.NewQuery(testTenant, []string{projectID})
	require.NoError(t, err)
	boom := errors.New("boom")

	_, err = getsummaries.NewHandler(&fakeFinder{err: boom}, &fakeAnalyses{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "project summaries")

	_, err = getsummaries.NewHandler(&fakeFinder{summaries: []list.ProjectSummary{{ID: projectID}}}, &fakeAnalyses{err: boom}).Execute(context.Background(), query)
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "latest analyses")
}

func TestExecuteRejectsAnInvalidTenant(t *testing.T) {
	query, err := getsummaries.NewQuery("not-a-uuid", nil)
	require.NoError(t, err)

	_, err = getsummaries.NewHandler(&fakeFinder{}, &fakeAnalyses{}).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "tenant id")
}
