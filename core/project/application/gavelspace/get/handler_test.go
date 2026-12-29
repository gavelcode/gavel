package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/get"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
	"github.com/usegavel/gavel/core/project/application/list"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "validName", input: "my-monorepo", wantErr: false},
		{name: "emptyName", input: "", wantErr: true},
		{name: "whitespaceName", input: "  ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := get.NewQuery(testTenant, testCase.input)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.input, query.Name().String())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { get.NewHandler(nil, projectsOf(&fakeSummaries{}, fakeAnalyses{})) })
	assert.Panics(t, func() { get.NewHandler(&fakeGavelspaceGetter{}, nil) })
}

func TestExecuteReturnsTheGavelspaceWithTheRefsOfItsProjectsAskedInOneCall(t *testing.T) {
	now := time.Now()
	first, second := uuid.NewString(), uuid.NewString()
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "my-monorepo", ProjectIDs: []string{first, second}, CreatedAt: now}}
	summaries := &fakeSummaries{summaries: []list.ProjectSummary{
		{ID: first, Key: "backend", Name: "Backend Service"},
		{ID: second, Key: "frontend", Name: "Frontend App"},
	}}
	h := get.NewHandler(fake, projectsOf(summaries, fakeAnalyses{first: {Verdict: "pass"}, second: {Verdict: "fail"}}))

	query, err := get.NewQuery(testTenant, "my-monorepo")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "my-monorepo", result.Name)
	assert.Equal(t, now, result.CreatedAt)
	require.Len(t, result.Projects, 2)
	assert.Equal(t, "backend", result.Projects[0].Key)
	assert.Equal(t, "pass", result.Projects[0].LatestVerdict)
	assert.Equal(t, "fail", result.Projects[1].LatestVerdict)
	assert.Equal(t, [][]string{{first, second}}, summaries.calls)
	assert.Equal(t, testTenant, summaries.tenantID.String())
}

func TestExecuteDoesNotAskForProjectsWhenTheGavelspaceHasNone(t *testing.T) {
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "empty"}}
	summaries := &fakeSummaries{}
	query, err := get.NewQuery(testTenant, "empty")
	require.NoError(t, err)

	result, err := get.NewHandler(fake, projectsOf(summaries, fakeAnalyses{})).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Projects)
	assert.Empty(t, summaries.calls)
}

func TestExecuteKeepsTheOrderOfTheProjectContextAndMapsEveryField(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "mono", ProjectIDs: []string{second, first}}}
	summaries := &fakeSummaries{summaries: []list.ProjectSummary{
		{ID: first, Key: "core", Name: "Core", DefaultBranch: "main"},
		{ID: second, Key: "web", Name: "Web", DefaultBranch: "trunk"},
	}}
	query, err := get.NewQuery(testTenant, "mono")
	require.NoError(t, err)

	result, err := get.NewHandler(fake, projectsOf(summaries, fakeAnalyses{first: {Verdict: "pass"}})).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []get.ProjectRefView{
		{ID: first, Key: "core", Name: "Core", DefaultBranch: "main", LatestVerdict: "pass"},
		{ID: second, Key: "web", Name: "Web", DefaultBranch: "trunk"},
	}, result.Projects)
	assert.Equal(t, [][]string{{second, first}}, summaries.calls)
}

func TestExecuteSaysWhichBranchTheVerdictIsOfWhenItIsAFormerOne(t *testing.T) {
	former, followed := uuid.NewString(), uuid.NewString()
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "mono", ProjectIDs: []string{former, followed}}}
	summaries := &fakeSummaries{summaries: []list.ProjectSummary{{ID: former, Key: "core", DefaultBranch: "main"}, {ID: followed, Key: "web", DefaultBranch: "main"}}}
	analyses := fakeAnalyses{
		former:   {Branch: "master", StandsIn: true, Verdict: "pass"},
		followed: {Branch: "main", Verdict: "pass"},
	}
	query, err := get.NewQuery(testTenant, "mono")
	require.NoError(t, err)

	result, err := get.NewHandler(fake, projectsOf(summaries, analyses)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "master", result.Projects[0].AnalysedBranch)
	assert.Empty(t, result.Projects[1].AnalysedBranch)
}

func TestExecuteSaysWhetherAGateJudgedTheLatestRun(t *testing.T) {
	gated, ungated := uuid.NewString(), uuid.NewString()
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "mono", ProjectIDs: []string{gated, ungated}}}
	summaries := &fakeSummaries{summaries: []list.ProjectSummary{{ID: gated, Key: "core"}, {ID: ungated, Key: "web"}}}
	analyses := fakeAnalyses{gated: {Verdict: "pass", JudgedByGate: true}, ungated: {Verdict: "pass"}}
	query, err := get.NewQuery(testTenant, "mono")
	require.NoError(t, err)

	result, err := get.NewHandler(fake, projectsOf(summaries, analyses)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.True(t, result.Projects[0].JudgedByGate)
	assert.False(t, result.Projects[1].JudgedByGate)
}

func TestExecuteRejectsAProjectIdThatIsNotAUUID(t *testing.T) {
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "mono", ProjectIDs: []string{"nope"}}}
	query, err := get.NewQuery(testTenant, "mono")
	require.NoError(t, err)

	_, err = get.NewHandler(fake, projectsOf(&fakeSummaries{}, fakeAnalyses{})).Execute(context.Background(), query)

	require.ErrorIs(t, err, getsummaries.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project summaries query")
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("gavelspace not found")
	fake := &fakeGavelspaceGetter{err: queryErr}
	h := get.NewHandler(fake, projectsOf(&fakeSummaries{}, fakeAnalyses{}))

	query, err := get.NewQuery(testTenant, "missing-repo")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestExecuteSaysThatTheProjectsOfTheGavelspaceCouldNotBeRead(t *testing.T) {
	refsErr := errors.New("boom")
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "mono", ProjectIDs: []string{uuid.NewString()}}}
	query, err := get.NewQuery(testTenant, "mono")
	require.NoError(t, err)

	_, err = get.NewHandler(fake, projectsOf(&fakeSummaries{err: refsErr}, fakeAnalyses{})).Execute(context.Background(), query)

	require.ErrorIs(t, err, refsErr)
	assert.Contains(t, err.Error(), "projects of gavelspace")
	assert.Contains(t, err.Error(), "summaries of projects")
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := get.NewQuery(testTenant, "")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewQueryRejectsEmptyTenant(t *testing.T) {
	_, err := get.NewQuery("", "my-monorepo")
	require.Error(t, err)
}

func TestNewQueryNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := get.NewQuery("not-a-uuid", "my-monorepo")

	require.ErrorIs(t, err, get.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.ErrorContains(t, err, "tenant id")
}

func TestAGavelspaceIsAskedForByTheNameTheCommandsKnowItBy(t *testing.T) {
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "backend"}}
	query, err := get.NewQuery(testTenant, " backend ")
	require.NoError(t, err)

	_, err = get.NewHandler(fake, projectsOf(&fakeSummaries{}, fakeAnalyses{})).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"backend"}, fake.asked)
}

func TestNewQueryRefusesANameThatCannotBeAGavelspace(t *testing.T) {
	for _, name := range []string{"..", ".", "a\x00b", "a\nb"} {
		_, err := get.NewQuery(testTenant, name)
		assert.ErrorIs(t, err, get.ErrInvalidQuery, "%q", name)
	}
}
