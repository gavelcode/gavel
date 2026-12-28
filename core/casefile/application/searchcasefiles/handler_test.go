package searchcasefiles_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant  = "22222222-2222-2222-2222-222222222222"
	testProject = "33333333-3333-3333-3333-333333333333"
)

type fakeKeys struct {
	keys map[string]string
	err  error
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) (map[string]string, error) {
	return f.keys, f.err
}

type fakeFinder struct {
	matches  []searchcasefiles.Match
	err      error
	tenantID tenant.TenantID
	text     string
	limit    int
	calls    int
}

func (f *fakeFinder) Find(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]searchcasefiles.Match, error) {
	f.calls++
	f.tenantID, f.text, f.limit = tenantID, text, limit
	return f.matches, f.err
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
			_, err := searchcasefiles.NewQuery(testCase.tenantID, testCase.text, testCase.limit)
			require.ErrorIs(t, err, searchcasefiles.ErrInvalidQuery)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewQueryKeepsTheTextWithoutTheSpacesAroundIt(t *testing.T) {
	query, err := searchcasefiles.NewQuery(testTenant, "  core ", 5)

	require.NoError(t, err)
	assert.Equal(t, testTenant, query.TenantID().String())
	assert.Equal(t, "core", query.Text())
	assert.Equal(t, 5, query.Limit())
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { searchcasefiles.NewHandler(nil, &fakeKeys{}) })
	assert.Panics(t, func() { searchcasefiles.NewHandler(&fakeFinder{}, nil) })
}

func TestExecuteAsksTheFinderInsideTheTenantAndNamesTheProjects(t *testing.T) {
	finder := &fakeFinder{matches: []searchcasefiles.Match{{ID: "c-1", CommitSHA: "abc1234def", Branch: "main", Outcome: "passed", ProjectID: testProject}}}
	query, err := searchcasefiles.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	result, err := searchcasefiles.NewHandler(finder, &fakeKeys{keys: map[string]string{testProject: "payments"}}).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	assert.Equal(t, "payments", result.Items[0].ProjectKey)
	assert.Equal(t, "c-1", result.Items[0].ID)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, "core", finder.text)
	assert.Equal(t, 7, finder.limit)
}

func TestExecuteSaysWhetherEachCaseFileWasJudged(t *testing.T) {
	finder := &fakeFinder{matches: []searchcasefiles.Match{
		{ID: "c-1", Outcome: "pass", ProjectID: testProject},
		{ID: "c-2", Outcome: "", ProjectID: testProject},
	}}
	query, err := searchcasefiles.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	result, err := searchcasefiles.NewHandler(finder, &fakeKeys{keys: map[string]string{testProject: "payments"}}).Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 2)
	assert.True(t, result.Items[0].Judged)
	assert.False(t, result.Items[1].Judged)
}

func TestExecuteSaysWhatItWasDoingWhenSomethingFails(t *testing.T) {
	cause := errors.New("database down")
	query, err := searchcasefiles.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	_, err = searchcasefiles.NewHandler(&fakeFinder{err: cause}, &fakeKeys{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "search case files")

	found := &fakeFinder{matches: []searchcasefiles.Match{{ID: "c-1", ProjectID: testProject}}}
	_, err = searchcasefiles.NewHandler(found, &fakeKeys{err: cause}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "project keys")
}
