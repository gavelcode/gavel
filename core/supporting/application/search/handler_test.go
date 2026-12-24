package search_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/search"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

func resultsOf(kind string, count int) []search.SearchResult {
	results := make([]search.SearchResult, 0, count)
	for range count {
		results = append(results, search.SearchResult{Type: kind, ID: kind, Title: kind})
	}
	return results
}

func TestNewQueryRejectsWhatCannotBeSearched(t *testing.T) {
	tests := []struct {
		name     string
		tenantID string
		text     string
		limit    int
	}{
		{name: "blankTenant", tenantID: " ", text: "findbugs", limit: 10},
		{name: "tenantThatIsNotAnId", tenantID: "not-a-uuid", text: "findbugs", limit: 10},
		{name: "emptyText", tenantID: testTenant, text: "", limit: 10},
		{name: "whitespaceText", tenantID: testTenant, text: "  ", limit: 10},
		{name: "zeroLimit", tenantID: testTenant, text: "findbugs", limit: 0},
		{name: "negativeLimit", tenantID: testTenant, text: "findbugs", limit: -1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := search.NewQuery(testCase.tenantID, testCase.text, testCase.limit)
			require.ErrorIs(t, err, search.ErrInvalidQuery)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewQueryNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := search.NewQuery("not-a-uuid", "findbugs", 10)

	require.ErrorIs(t, err, search.ErrInvalidQuery)
	assert.ErrorContains(t, err, "tenant id")
}

func TestNewQueryKeepsWhatItWasGiven(t *testing.T) {
	query, err := search.NewQuery(testTenant, "findbugs", 10)

	require.NoError(t, err)
	assert.Equal(t, testTenant, query.TenantID().String())
	assert.Equal(t, "findbugs", query.Text())
	assert.Equal(t, 10, query.Limit())
}

func TestNewHandlerPanicsWithoutSources(t *testing.T) {
	assert.Panics(t, func() { search.NewHandler() })
	assert.Panics(t, func() { search.NewHandler(&fakeSource{}, nil) })
}

func TestExecuteAsksEverySourceInsideTheTenantWithTheTextTyped(t *testing.T) {
	first, second := &fakeSource{}, &fakeSource{}
	query, err := search.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := search.NewHandler(first, second).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Equal(t, []asked{{tenantID: testTenant, text: "core", limit: 10}}, first.asks)
	assert.Equal(t, []asked{{tenantID: testTenant, text: "core", limit: 10}}, second.asks)
}

func TestExecuteKeepsTheOrderOfTheSourcesAndAsksOnlyForWhatIsLeft(t *testing.T) {
	projects := &fakeSource{results: resultsOf("project", 2)}
	caseFiles := &fakeSource{results: resultsOf("casefile", 5)}
	findings := &fakeSource{results: resultsOf("finding", 5)}
	query, err := search.NewQuery(testTenant, "core", 6)
	require.NoError(t, err)

	result, err := search.NewHandler(projects, caseFiles, findings).Execute(context.Background(), query)

	require.NoError(t, err)
	kinds := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		kinds = append(kinds, item.Type)
	}
	assert.Equal(t, []string{"project", "project", "casefile", "casefile", "casefile", "casefile"}, kinds)
	assert.Equal(t, 6, projects.asks[0].limit)
	assert.Equal(t, 4, caseFiles.asks[0].limit)
	assert.Empty(t, findings.asks)
}

func TestExecuteDoesNotAskTheNextSourceOnceTheLimitIsFull(t *testing.T) {
	projects := &fakeSource{results: resultsOf("project", 3)}
	caseFiles := &fakeSource{results: resultsOf("casefile", 3)}
	query, err := search.NewQuery(testTenant, "core", 3)
	require.NoError(t, err)

	result, err := search.NewHandler(projects, caseFiles).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Len(t, result.Items, 3)
	assert.Empty(t, caseFiles.asks)
}

func TestExecuteFailsWhenASourceFailsInsteadOfAnsweringPartially(t *testing.T) {
	cause := errors.New("search engine down")
	projects := &fakeSource{results: resultsOf("project", 1)}
	caseFiles := &fakeSource{err: cause}
	query, err := search.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := search.NewHandler(projects, caseFiles).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Empty(t, result.Items)
}
