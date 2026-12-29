package getbykey_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		wantErr bool
	}{
		{name: "validQuery", key: "my-project", wantErr: false},
		{name: "emptyKey", key: "", wantErr: true},
		{name: "whitespaceKey", key: "  ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := getbykey.NewQuery(testTenant.String(), testCase.key)
			if testCase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, getbykey.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.key, query.Key())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getbykey.NewHandler(nil, &fakeAnalyses{}) })
}

func TestExecuteReturnsResult(t *testing.T) {
	now := time.Now()
	expected := &getbykey.ProjectDetail{
		ID:            "proj-1",
		Key:           "my-project",
		Name:          "My Project",
		DefaultBranch: "main",
		CreatedAt:     now,
		TargetPattern: "//...",
		Languages:     []string{"java", "go"},
		QualityGateRules: []getbykey.QualityGateRuleView{
			{Subtype: "bug", StrategyType: "absolute"},
		},
	}
	fake := &fakeProjectKeyGetter{result: expected}
	h := getbykey.NewHandler(fake, &fakeAnalyses{})

	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, expected.ID, result.ID)
	assert.Equal(t, expected.Key, result.Key)
	assert.Equal(t, expected.Name, result.Name)
	assert.Equal(t, expected.Languages, result.Languages)
	assert.Equal(t, expected.QualityGateRules, result.QualityGateRules)
}

func TestExecuteCompletesTheViewWithTheLatestAnalysis(t *testing.T) {
	found := &getbykey.ProjectDetail{ID: "proj-1", Key: "my-project", DefaultBranch: "trunk"}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		"proj-1": {Verdict: "fail", TotalFindings: counted(8), SeverityCounts: map[string]int{"error": 5, "warning": 3}},
	}}
	h := getbykey.NewHandler(&fakeProjectKeyGetter{result: found}, analyses)
	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "fail", result.LatestVerdict)
	require.NotNil(t, result.TotalFindings)
	assert.Equal(t, 8, *result.TotalFindings)
	assert.Equal(t, map[string]int{"error": 5, "warning": 3}, result.SeverityCounts)
	assert.Equal(t, 1, analyses.calls)
	assert.Equal(t, []latestanalysis.Followed{{ProjectID: "proj-1", Branch: "trunk"}}, analyses.asked)
	assert.True(t, testTenant.Equal(analyses.tenantID))
	assert.Empty(t, found.LatestVerdict, "the finder's own result is not modified")
}

func TestExecuteSaysWhichBranchTheLatestAnalysisIsOfWhenItIsNotTheFollowedOne(t *testing.T) {
	found := &getbykey.ProjectDetail{ID: "proj-1", Key: "my-project", DefaultBranch: "main"}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		"proj-1": {Branch: "trunk", StandsIn: true, Verdict: "pass", TotalFindings: counted(1)},
	}}
	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	result, err := getbykey.NewHandler(&fakeProjectKeyGetter{result: found}, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "trunk", result.AnalysedBranch)
}

func TestExecuteSaysNothingOfTheBranchWhenTheLatestAnalysisIsOfTheFollowedOne(t *testing.T) {
	found := &getbykey.ProjectDetail{ID: "proj-1", Key: "my-project", DefaultBranch: "main"}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{
		"proj-1": {Branch: "main", Verdict: "pass", TotalFindings: counted(1)},
	}}
	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	result, err := getbykey.NewHandler(&fakeProjectKeyGetter{result: found}, analyses).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.AnalysedBranch)
}

func TestExecuteAnswersEmptyWhenTheProjectHasNoAnalysis(t *testing.T) {
	found := &getbykey.ProjectDetail{ID: "proj-1", Key: "my-project"}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{}}
	h := getbykey.NewHandler(&fakeProjectKeyGetter{result: found}, analyses)
	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.LatestVerdict)
	require.NotNil(t, result.TotalFindings, "a project never analysed has no findings, as deliberate")
	assert.Zero(t, *result.TotalFindings)
	assert.NotNil(t, result.SeverityCounts)
	assert.Empty(t, result.SeverityCounts)
}

func TestExecuteSaysNothingOfTheFindingsWhenTheLastRunDidNotLookForThem(t *testing.T) {
	found := &getbykey.ProjectDetail{ID: "proj-1", Key: "my-project"}
	analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{"proj-1": {Verdict: "pass"}}}
	h := getbykey.NewHandler(&fakeProjectKeyGetter{result: found}, analyses)
	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.LatestVerdict)
	assert.Nil(t, result.TotalFindings)
	assert.Nil(t, result.SeverityCounts)
}

func counted(count int) *int { return &count }

func TestExecutePropagatesTheAnalysisError(t *testing.T) {
	analysisErr := errors.New("analysis unavailable")
	analyses := &fakeAnalyses{err: analysisErr}
	h := getbykey.NewHandler(&fakeProjectKeyGetter{result: &getbykey.ProjectDetail{ID: "proj-1"}}, analyses)
	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, analysisErr)
}

func TestNewHandlerPanicsOnNilAnalyses(t *testing.T) {
	assert.Panics(t, func() { getbykey.NewHandler(&fakeProjectKeyGetter{}, nil) })
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("connection failed")
	fake := &fakeProjectKeyGetter{err: queryErr}
	h := getbykey.NewHandler(fake, &fakeAnalyses{})

	query, err := getbykey.NewQuery(testTenant.String(), "my-project")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := getbykey.NewQuery(testTenant.String(), "")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestExecuteSaysWhetherAGateJudgedTheLatestRun(t *testing.T) {
	for _, judged := range []bool{true, false} {
		analyses := &fakeAnalyses{byProject: map[string]latestanalysis.Analysis{"proj-1": {Verdict: "pass", JudgedByGate: judged}}}
		h := getbykey.NewHandler(&fakeProjectKeyGetter{result: &getbykey.ProjectDetail{ID: "proj-1", Key: "my-project", DefaultBranch: "main"}}, analyses)
		query, err := getbykey.NewQuery(testTenant.String(), "my-project")
		require.NoError(t, err)

		result, err := h.Execute(context.Background(), query)

		require.NoError(t, err)
		assert.Equal(t, judged, result.JudgedByGate)
	}
}
