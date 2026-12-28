package searchfindings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant  = "22222222-2222-2222-2222-222222222222"
	testProject = "33333333-3333-3333-3333-333333333333"
)

type fakeFinder struct {
	matches  []searchfindings.Match
	err      error
	tenantID tenant.TenantID
	followed []listfindings.ProjectBranch
	text     string
	limit    int
	calls    int
}

func (f *fakeFinder) Find(_ context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, text string, limit int) ([]searchfindings.Match, error) {
	f.calls++
	f.tenantID, f.followed, f.text, f.limit = tenantID, followed, text, limit
	return f.matches, f.err
}

type fakeFollowed struct {
	branches []listfindings.ProjectBranch
	err      error
	asked    []projectvo.ProjectID
}

func (f *fakeFollowed) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) ([]listfindings.ProjectBranch, error) {
	f.asked = projectIDs
	return f.branches, f.err
}

type fakeKeys struct {
	keys map[string]string
	err  error
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) (map[string]string, error) {
	return f.keys, f.err
}

func mainOfTheProject(t *testing.T) []listfindings.ProjectBranch {
	t.Helper()
	projectID, err := projectvo.ParseProjectID(testProject)
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	return []listfindings.ProjectBranch{{ProjectID: projectID, Branch: branch}}
}

func newHandler(finder *fakeFinder, followed *fakeFollowed, keys *fakeKeys) *searchfindings.Handler {
	return searchfindings.NewHandler(finder, followed, keys)
}

func TestNewQueryRejectsWhatCannotBeSearched(t *testing.T) {
	tests := []struct {
		name     string
		tenantID string
		text     string
		limit    int
	}{
		{name: "blankTenant", tenantID: " ", text: "core", limit: 5},
		{name: "blankText", tenantID: testTenant, text: "  ", limit: 5},
		{name: "zeroLimit", tenantID: testTenant, text: "core", limit: 0},
		{name: "negativeLimit", tenantID: testTenant, text: "core", limit: -1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := searchfindings.NewQuery(testCase.tenantID, testCase.text, testCase.limit)
			require.ErrorIs(t, err, searchfindings.ErrInvalidQuery)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewQueryKeepsTheTextWithoutTheSpacesAroundIt(t *testing.T) {
	query, err := searchfindings.NewQuery(testTenant, "  core \t", 5)

	require.NoError(t, err)
	assert.Equal(t, testTenant, query.TenantID().String())
	assert.Equal(t, "core", query.Text())
	assert.Equal(t, 5, query.Limit())
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { searchfindings.NewHandler(nil, &fakeFollowed{}, &fakeKeys{}) })
	assert.Panics(t, func() { searchfindings.NewHandler(&fakeFinder{}, nil, &fakeKeys{}) })
	assert.Panics(t, func() { searchfindings.NewHandler(&fakeFinder{}, &fakeFollowed{}, nil) })
}

func TestExecuteSearchesOnlyTheBranchesTheProjectsFollow(t *testing.T) {
	followed := &fakeFollowed{branches: mainOfTheProject(t)}
	finder := &fakeFinder{matches: []searchfindings.Match{{ID: "7", RuleID: "NP", FilePath: "a.go", Line: 3, CaseFileID: "c-1", ProjectID: testProject}}}
	query, err := searchfindings.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	result, err := newHandler(finder, followed, &fakeKeys{keys: map[string]string{testProject: "payments"}}).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	assert.Equal(t, "payments", result.Items[0].ProjectKey)
	assert.Equal(t, "NP", result.Items[0].RuleID)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, followed.branches, finder.followed)
	assert.Equal(t, "core", finder.text)
	assert.Equal(t, 7, finder.limit)
	assert.Empty(t, followed.asked)
}

func TestExecuteFindsNothingWhenNoProjectFollowsABranch(t *testing.T) {
	finder := &fakeFinder{matches: []searchfindings.Match{{ID: "7"}}}
	query, err := searchfindings.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	result, err := newHandler(finder, &fakeFollowed{}, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, finder.calls)
}

func TestExecuteSaysWhatItWasDoingWhenSomethingFails(t *testing.T) {
	cause := errors.New("database down")
	query, err := searchfindings.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)
	matches := []searchfindings.Match{{ID: "7", ProjectID: testProject}}

	cases := map[string]struct {
		finder   *fakeFinder
		followed *fakeFollowed
		keys     *fakeKeys
		message  string
	}{
		"finder":   {finder: &fakeFinder{err: cause}, followed: &fakeFollowed{branches: mainOfTheProject(t)}, keys: &fakeKeys{}, message: "search findings"},
		"followed": {finder: &fakeFinder{}, followed: &fakeFollowed{err: cause}, keys: &fakeKeys{}, message: "branches followed by the projects"},
		"keys":     {finder: &fakeFinder{matches: matches}, followed: &fakeFollowed{branches: mainOfTheProject(t)}, keys: &fakeKeys{err: cause}, message: "project keys"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := newHandler(tc.finder, tc.followed, tc.keys).Execute(context.Background(), query)

			require.ErrorIs(t, err, cause)
			assert.Contains(t, err.Error(), tc.message)
		})
	}
}
