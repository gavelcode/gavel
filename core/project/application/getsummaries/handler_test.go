package getsummaries_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	summaries []list.ProjectSummary
	err       error
	calls     [][]string
}

func (f *fakeFinder) SummariesOrderedByName(_ context.Context, _ tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]list.ProjectSummary, error) {
	asked := make([]string, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		asked = append(asked, projectID.String())
	}
	f.calls = append(f.calls, asked)
	return f.summaries, f.err
}

type fakeAnalyses struct {
	byProject map[string]latestanalysis.Analysis
	err       error
	calls     int
	asked     []latestanalysis.Followed
}

func (f *fakeAnalyses) OfProjects(_ context.Context, _ tenant.TenantID, followed []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	f.calls++
	f.asked = followed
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
		{ID: first, Key: "core", Name: "Core", DefaultBranch: "main"},
		{ID: second, Key: "web", Name: "Web", DefaultBranch: "trunk"},
	}}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		first: {Verdict: "pass", TotalFindings: counted(2)},
	}}
	query, err := getsummaries.NewQuery(testTenant, []string{first, second})
	require.NoError(t, err)

	result, err := getsummaries.NewHandler(finder, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Summaries, 2)
	assert.Equal(t, "pass", result.Summaries[0].LatestVerdict)
	require.NotNil(t, result.Summaries[0].TotalFindings)
	assert.Equal(t, 2, *result.Summaries[0].TotalFindings)
	assert.Empty(t, result.Summaries[1].LatestVerdict)
	assert.Equal(t, [][]string{{first, second}}, finder.calls)
	assert.Equal(t, 1, analyses.calls)
	assert.Equal(t, []latestanalysis.Followed{{ProjectID: first, Branch: "main"}, {ProjectID: second, Branch: "trunk"}}, analyses.asked)
}

func TestExecuteSaysWhichBranchEachSummaryIsOfWhenItIsNotTheFollowedOne(t *testing.T) {
	former, followed := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{summaries: []list.ProjectSummary{
		{ID: former, Key: "core", DefaultBranch: "main"},
		{ID: followed, Key: "web", DefaultBranch: "main"},
	}}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		former:   {Branch: "trunk", StandsIn: true, Verdict: "pass"},
		followed: {Branch: "main", Verdict: "pass"},
	}}
	query, err := getsummaries.NewQuery(testTenant, []string{former, followed})
	require.NoError(t, err)

	result, err := getsummaries.NewHandler(finder, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "trunk", result.Summaries[0].AnalysedBranch)
	assert.Empty(t, result.Summaries[1].AnalysedBranch)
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

func counted(count int) *int { return &count }
