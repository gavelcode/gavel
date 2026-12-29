package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/application/list"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		limit   int
		offset  int
		wantErr bool
	}{
		{name: "validQuery", limit: 10, offset: 0, wantErr: false},
		{name: "zeroLimit", limit: 0, offset: 0, wantErr: true},
		{name: "negativeLimit", limit: -1, offset: 0, wantErr: true},
		{name: "negativeOffset", limit: 10, offset: -1, wantErr: true},
		{name: "validWithOffset", limit: 5, offset: 20, wantErr: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := list.NewQuery(testTenant.String(), testCase.limit, testCase.offset)
			if testCase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, list.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.limit, query.Limit())
			assert.Equal(t, testCase.offset, query.Offset())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(nil, &fakeAnalyses{}) })
	assert.Panics(t, func() { list.NewHandler(&fakeProjectLister{}, nil) })
}

func TestExecuteReturnsResult(t *testing.T) {
	now := time.Now()
	expected := []list.ProjectSummary{
		{
			ID:            "proj-1",
			Key:           "my-project",
			Name:          "My Project",
			DefaultBranch: "main",
			CreatedAt:     now,
		},
	}
	fake := &fakeProjectLister{items: expected, total: 42}
	h := list.NewHandler(fake, &fakeAnalyses{})

	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.NotNil(t, result.Items[0].TotalFindings, "a project never analysed has no findings")
	assert.Zero(t, *result.Items[0].TotalFindings)
	result.Items[0].TotalFindings = nil
	assert.Equal(t, expected, result.Items)
	assert.Equal(t, 42, result.Total)
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("connection failed")
	fake := &fakeProjectLister{err: queryErr}
	h := list.NewHandler(fake, &fakeAnalyses{})

	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := list.NewQuery(testTenant.String(), 0, 0)
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestExecuteCompletesEveryProjectWithOneQueryForTheWholePage(t *testing.T) {
	fake := &fakeProjectLister{items: []list.ProjectSummary{{ID: "proj-1", DefaultBranch: "main"}, {ID: "proj-2", DefaultBranch: "trunk"}, {ID: "proj-3", DefaultBranch: "main"}}, total: 3}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		"proj-1": {Verdict: "pass", TotalFindings: counted(10)},
		"proj-3": {Verdict: "fail", TotalFindings: counted(2)},
	}}
	h := list.NewHandler(fake, analyses)
	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 3)
	assert.Equal(t, "pass", result.Items[0].LatestVerdict)
	require.NotNil(t, result.Items[0].TotalFindings)
	assert.Equal(t, 10, *result.Items[0].TotalFindings)
	assert.Empty(t, result.Items[1].LatestVerdict)
	require.NotNil(t, result.Items[1].TotalFindings, "a project never analysed has no findings, as deliberate")
	assert.Zero(t, *result.Items[1].TotalFindings)
	assert.Equal(t, "fail", result.Items[2].LatestVerdict)
	assert.Equal(t, 1, analyses.calls)
	assert.Equal(t, []latestanalysis.Followed{{ProjectID: "proj-1", Branch: "main"}, {ProjectID: "proj-2", Branch: "trunk"}, {ProjectID: "proj-3", Branch: "main"}}, analyses.asked)
	assert.True(t, testTenant.Equal(analyses.tenantID))
}

func TestExecuteAsksNothingForAnEmptyPage(t *testing.T) {
	analyses := &fakeAnalyses{}
	h := list.NewHandler(&fakeProjectLister{}, analyses)
	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, analyses.calls)
}

func TestExecutePropagatesTheAnalysisError(t *testing.T) {
	analysisErr := errors.New("analysis unavailable")
	h := list.NewHandler(&fakeProjectLister{items: []list.ProjectSummary{{ID: "proj-1"}}, total: 1}, &fakeAnalyses{err: analysisErr})
	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, analysisErr)
}

func counted(count int) *int { return &count }

func TestExecuteLeavesTheFindingsOfAProjectWhoseLastRunDidNotLookForThemUnknown(t *testing.T) {
	fake := &fakeProjectLister{items: []list.ProjectSummary{{ID: "proj-1", DefaultBranch: "main"}}, total: 1}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{"proj-1": {Verdict: "pass"}}}
	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	result, err := list.NewHandler(fake, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Items[0].LatestVerdict)
	assert.Nil(t, result.Items[0].TotalFindings)
}

func TestExecuteSaysWhetherAGateJudgedTheLatestRunOfEachProject(t *testing.T) {
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		"gated":   {Verdict: "pass", JudgedByGate: true},
		"ungated": {Verdict: "pass"},
	}}
	h := list.NewHandler(&fakeProjectLister{items: []list.ProjectSummary{{ID: "gated", DefaultBranch: "main"}, {ID: "ungated", DefaultBranch: "main"}}, total: 2}, analyses)
	query, err := list.NewQuery(testTenant.String(), 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.True(t, result.Items[0].JudgedByGate)
	assert.False(t, result.Items[1].JudgedByGate)
}
