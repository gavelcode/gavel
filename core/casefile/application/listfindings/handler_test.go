package listfindings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	list "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		filters list.Criteria
		limit   int
		offset  int
		wantErr bool
	}{
		{name: "validQuery", filters: list.Criteria{ProjectID: projectOne}, limit: 10, offset: 0, wantErr: false},
		{name: "emptyFilters", filters: list.Criteria{}, limit: 10, offset: 0, wantErr: false},
		{name: "zeroLimit", filters: list.Criteria{}, limit: 0, offset: 0, wantErr: true},
		{name: "negativeLimit", filters: list.Criteria{}, limit: -1, offset: 0, wantErr: true},
		{name: "negativeOffset", filters: list.Criteria{}, limit: 10, offset: -1, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", testCase.filters, testCase.limit, testCase.offset)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.filters.Tool, query.Filters().Tool)
			assert.Equal(t, testCase.limit, query.Limit())
			assert.Equal(t, testCase.offset, query.Offset())
		})
	}
}

func TestNewQueryParsesTheSeverityAndTheStatusOfTheFilters(t *testing.T) {
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Severity: "warning", Status: "not_compared"}, 10, 0)

	require.NoError(t, err)
	assert.True(t, query.Filters().Severity.Equal(finding.SeverityWarning))
	assert.True(t, query.Filters().Status.Equal(changes.StatusNotCompared))
}

func TestNewQueryTakesBlankSeverityAndStatusAsNoFilter(t *testing.T) {
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Severity: "  ", Status: ""}, 10, 0)

	require.NoError(t, err)
	assert.True(t, query.Filters().Severity.IsZero())
	assert.True(t, query.Filters().Status.IsZero())
}

func TestNewQueryRefusesASeverityOrStatusThatDoesNotExistAndListsTheAcceptedOnes(t *testing.T) {
	tests := []struct {
		name     string
		criteria list.Criteria
		accepted string
	}{
		{name: "severity", criteria: list.Criteria{Severity: "critical"}, accepted: "error, warning, note"},
		{name: "severity in capitals", criteria: list.Criteria{Severity: "ERROR"}, accepted: "error, warning, note"},
		{name: "status", criteria: list.Criteria{Status: "resolved"}, accepted: "new, existing, not_compared"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", testCase.criteria, 10, 0)

			require.ErrorIs(t, err, list.ErrInvalidQuery)
			assert.Contains(t, err.Error(), testCase.accepted)
		})
	}
}

const (
	projectOne  = "33333333-3333-3333-3333-333333333331"
	projectTwo  = "33333333-3333-3333-3333-333333333332"
	projectGone = "33333333-3333-3333-3333-333333333339"
)

func projectIDOf(t *testing.T, raw string) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(raw)
	require.NoError(t, err)
	return id
}

func TestNewQueryParsesTheIdsOfTheFiltersAndSaysWhichIsWrong(t *testing.T) {
	caseFile := "44444444-4444-4444-4444-444444444444"

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectOne, CaseFileID: caseFile}, 10, 0)

	require.NoError(t, err)
	assert.Equal(t, projectOne, query.Filters().ProjectID.String())
	assert.Equal(t, caseFile, query.Filters().CaseFileID.String())

	_, err = list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: "proj-1"}, 10, 0)
	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")

	_, err = list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{CaseFileID: "nope"}, 10, 0)
	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "case file id")
}

func TestExecuteRefusesAFindingWhoseProjectIsNotAnId(t *testing.T) {
	fake := &fakeFindingLister{total: 1, items: []list.FindingView{{FingerprintID: "a", ProjectID: "p-1"}}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{}, mainOfBoth(t)).Execute(context.Background(), query)

	require.Error(t, err)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(nil, &fakeGavelspaces{}, &fakeKeys{}, mainOfBoth(t)) })
	assert.Panics(t, func() { list.NewHandler(&fakeFindingLister{}, nil, &fakeKeys{}, mainOfBoth(t)) })
	assert.Panics(t, func() { list.NewHandler(&fakeFindingLister{}, &fakeGavelspaces{}, nil, mainOfBoth(t)) })
}

func TestExecuteReturnsResult(t *testing.T) {
	expected := []list.FindingView{
		{
			Tool:          "pmd",
			RuleID:        "UnusedVariable",
			Severity:      "warning",
			FilePath:      "src/Main.java",
			Line:          42,
			Message:       "Unused variable 'x'",
			FingerprintID: "fp-1",
			Status:        "new",
			Source:        "static-analysis",
		},
		{
			Tool:          "spotbugs",
			RuleID:        "NP_NULL_ON_SOME_PATH",
			Severity:      "error",
			FilePath:      "src/Service.java",
			Line:          17,
			Message:       "Possible null pointer dereference",
			FingerprintID: "fp-2",
			Status:        "baseline",
			Source:        "static-analysis",
		},
	}
	fake := &fakeFindingLister{items: expected, total: 25}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{keys: map[string]string{projectOne: "core"}}, mainOfBoth(t))

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectOne}, 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, expected, result.Items)
	assert.Equal(t, 25, result.Total)
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("connection failed")
	fake := &fakeFindingLister{err: queryErr}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{}, mainOfBoth(t))

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 0, 0)
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestExecuteNamesEveryFindingAfterItsProjectWithOneQueryForThePage(t *testing.T) {
	fake := &fakeFindingLister{total: 3, items: []list.FindingView{
		{FingerprintID: "a", ProjectID: projectOne},
		{FingerprintID: "b", ProjectID: projectTwo},
		{FingerprintID: "c", ProjectID: projectOne},
		{FingerprintID: "d", ProjectID: projectGone},
	}}
	keys := &fakeKeys{keys: map[string]string{projectOne: "core", projectTwo: "web"}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	result, err := list.NewHandler(fake, &fakeGavelspaces{}, keys, mainOfBoth(t)).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, keys.calls, 1)
	assert.ElementsMatch(t, []projectvo.ProjectID{projectIDOf(t, projectOne), projectIDOf(t, projectTwo), projectIDOf(t, projectGone)}, keys.calls[0])
	names := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		names = append(names, item.ProjectKey)
	}
	assert.Equal(t, []string{"core", "web", "core", ""}, names)
}

func TestExecuteFiltersByTheProjectsOfTheGavelspace(t *testing.T) {
	fake := &fakeFindingLister{}
	gavelspaces := &fakeGavelspaces{ids: map[string][]projectvo.ProjectID{"gavel": {projectIDOf(t, projectOne), projectIDOf(t, projectTwo)}}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Gavelspace: "gavel", Tool: "pmd"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces, &fakeKeys{}, mainOfBoth(t)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []projectvo.ProjectID{projectIDOf(t, projectOne), projectIDOf(t, projectTwo)}, fake.filters.ProjectIDs)
	assert.Equal(t, "pmd", fake.filters.Tool)
}

func TestExecuteAnswersEmptyForAGavelspaceWithoutProjectsWithoutAskingTheFinder(t *testing.T) {
	fake := &fakeFindingLister{items: []list.FindingView{{FingerprintID: "a"}}, total: 1}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Gavelspace: "unknown"}, 10, 0)
	require.NoError(t, err)

	result, err := list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{}, mainOfBoth(t)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, result.Total)
	assert.Zero(t, fake.calls)
}

func TestExecuteDoesNotAskForKeysWhenThePageIsEmpty(t *testing.T) {
	keys := &fakeKeys{}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(&fakeFindingLister{}, &fakeGavelspaces{}, keys, mainOfBoth(t)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, keys.calls)
}

func TestExecutePropagatesGavelspaceAndKeyFailures(t *testing.T) {
	boom := errors.New("down")
	withGavelspace, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Gavelspace: "gavel"}, 10, 0)
	require.NoError(t, err)
	_, err = list.NewHandler(&fakeFindingLister{}, &fakeGavelspaces{err: boom}, &fakeKeys{}, mainOfBoth(t)).Execute(context.Background(), withGavelspace)
	require.ErrorIs(t, err, boom)

	plain, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)
	paged := &fakeFindingLister{items: []list.FindingView{{ProjectID: projectOne}}, total: 1}
	_, err = list.NewHandler(paged, &fakeGavelspaces{}, &fakeKeys{err: boom}, mainOfBoth(t)).Execute(context.Background(), plain)
	require.ErrorIs(t, err, boom)
}

func mainOfBoth(t *testing.T) *fakeFollowed {
	t.Helper()
	return &fakeFollowed{followed: []list.ProjectBranch{
		{ProjectID: projectIDOf(t, projectOne), Branch: branchOf(t, "main")},
		{ProjectID: projectIDOf(t, projectTwo), Branch: branchOf(t, "trunk")},
	}}
}

func branchOf(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func TestNewHandlerPanicsOnANilFollowedBranches(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(&fakeFindingLister{}, &fakeGavelspaces{}, &fakeKeys{}, nil) })
}

func TestExecuteWithoutACaseFileAsksTheFinderForTheBranchOfEveryProject(t *testing.T) {
	fake := &fakeFindingLister{}
	followed := mainOfBoth(t)
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{}, followed).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, [][]projectvo.ProjectID{nil}, followed.calls)
	assert.Equal(t, followed.followed, fake.filters.Followed)
}

func TestExecuteWithAProjectAsksOnlyForItsBranch(t *testing.T) {
	fake := &fakeFindingLister{}
	followed := mainOfBoth(t)
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectTwo}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{keys: map[string]string{projectTwo: "web"}}, followed).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, [][]projectvo.ProjectID{{projectIDOf(t, projectTwo)}}, followed.calls)
	require.Len(t, fake.filters.Followed, 1)
	assert.Equal(t, "trunk", fake.filters.Followed[0].Branch.String())
}

func TestExecuteWithAGavelspaceAsksForTheBranchesOfItsProjects(t *testing.T) {
	fake := &fakeFindingLister{}
	followed := mainOfBoth(t)
	gavelspaces := &fakeGavelspaces{ids: map[string][]projectvo.ProjectID{"gavel": {projectIDOf(t, projectOne)}}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Gavelspace: "gavel"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces, &fakeKeys{}, followed).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, fake.filters.Followed, 1)
	assert.True(t, fake.filters.Followed[0].ProjectID.Equal(projectIDOf(t, projectOne)))
}

func TestExecuteWithACaseFileDoesNotAskForFollowedBranches(t *testing.T) {
	fake := &fakeFindingLister{}
	followed := mainOfBoth(t)
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{CaseFileID: "44444444-4444-4444-4444-444444444444"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{}, followed).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, followed.calls)
	assert.Equal(t, 1, fake.calls)
	assert.Empty(t, fake.filters.Followed)
}

func TestExecuteAnswersEmptyWhenNoProjectFollowsAnyBranchWithoutAskingTheFinder(t *testing.T) {
	fake := &fakeFindingLister{items: []list.FindingView{{FingerprintID: "a"}}, total: 1}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	result, err := list.NewHandler(fake, &fakeGavelspaces{}, &fakeKeys{}, &fakeFollowed{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, result.Total)
	assert.Zero(t, fake.calls)
}

func TestExecutePropagatesAFailureOfTheFollowedBranches(t *testing.T) {
	boom := errors.New("projects down")
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(&fakeFindingLister{}, &fakeGavelspaces{}, &fakeKeys{}, &fakeFollowed{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
}

func TestExecuteOfAProjectIdThatDoesNotExistIsNotFoundAndListsNothing(t *testing.T) {
	fake := &fakeFindingLister{items: []list.FindingView{{FingerprintID: "a"}}, total: 1}
	keys := &fakeKeys{keys: map[string]string{projectTwo: "web"}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectOne}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, keys, mainOfBoth(t)).Execute(context.Background(), query)

	require.ErrorIs(t, err, list.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	assert.Zero(t, fake.calls)
}

func TestExecuteOfAProjectIdThatExistsListsItsFindings(t *testing.T) {
	fake := &fakeFindingLister{total: 0}
	keys := &fakeKeys{keys: map[string]string{projectOne: "core"}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectOne}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, keys, mainOfBoth(t)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, fake.calls)
}
