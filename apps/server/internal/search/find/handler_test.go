package find_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

func resultsOf(kind find.Kind, count int) []find.SearchResult {
	results := make([]find.SearchResult, 0, count)
	for range count {
		results = append(results, find.SearchResult{Type: kind, ID: string(kind), RuleID: string(kind)})
	}
	return results
}

func countsByKind(items []find.SearchResult) map[find.Kind]int {
	counts := map[find.Kind]int{}
	for _, item := range items {
		counts[item.Type]++
	}
	return counts
}

func kindsInOrder(items []find.SearchResult) []find.Kind {
	kinds := make([]find.Kind, 0, len(items))
	for _, item := range items {
		if len(kinds) == 0 || kinds[len(kinds)-1] != item.Type {
			kinds = append(kinds, item.Type)
		}
	}
	return kinds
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
			_, err := find.NewQuery(testCase.tenantID, testCase.text, testCase.limit)
			require.ErrorIs(t, err, find.ErrInvalidQuery)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewQueryNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := find.NewQuery("not-a-uuid", "findbugs", 10)

	require.ErrorIs(t, err, find.ErrInvalidQuery)
	assert.ErrorContains(t, err, "tenant id")
}

func TestNewQueryKeepsTheTextWithoutTheSpacesAroundIt(t *testing.T) {
	query, err := find.NewQuery(testTenant, "  findbugs\t", 10)

	require.NoError(t, err)
	assert.Equal(t, testTenant, query.TenantID().String())
	assert.Equal(t, "findbugs", query.Text())
	assert.Equal(t, 10, query.Limit())
}

func TestNewHandlerPanicsWithoutSources(t *testing.T) {
	assert.Panics(t, func() { find.NewHandler() })
	assert.Panics(t, func() { find.NewHandler(&fakeSource{}, nil) })
}

func TestExecuteAsksEverySourceInsideTheTenantWithTheTextTyped(t *testing.T) {
	first, second := &fakeSource{}, &fakeSource{}
	query, err := find.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := find.NewHandler(first, second).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Equal(t, []asked{{tenantID: testTenant, text: "core", limit: 10}}, first.asks)
	assert.Equal(t, []asked{{tenantID: testTenant, text: "core", limit: 10}}, second.asks)
}

func TestExecuteGivesEveryKindAnEqualShareOfTheLimit(t *testing.T) {
	projects := &fakeSource{results: resultsOf(find.KindProject, 5)}
	caseFiles := &fakeSource{results: resultsOf(find.KindCaseFile, 5)}
	findings := &fakeSource{results: resultsOf(find.KindFinding, 5)}
	query, err := find.NewQuery(testTenant, "core", 6)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles, findings).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, map[find.Kind]int{find.KindProject: 2, find.KindCaseFile: 2, find.KindFinding: 2}, countsByKind(result.Items))
	assert.Equal(t, []find.Kind{find.KindProject, find.KindCaseFile, find.KindFinding}, kindsInOrder(result.Items))
}

func TestExecuteGivesTheRemainderOfAnUnevenLimitToTheFirstKinds(t *testing.T) {
	projects := &fakeSource{results: resultsOf(find.KindProject, 9)}
	caseFiles := &fakeSource{results: resultsOf(find.KindCaseFile, 9)}
	findings := &fakeSource{results: resultsOf(find.KindFinding, 9)}
	query, err := find.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles, findings).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, map[find.Kind]int{find.KindProject: 4, find.KindCaseFile: 3, find.KindFinding: 3}, countsByKind(result.Items))
}

func TestExecuteLetsOtherKindsUseTheShareAKindDidNotUse(t *testing.T) {
	projects := &fakeSource{}
	caseFiles := &fakeSource{results: resultsOf(find.KindCaseFile, 50)}
	findings := &fakeSource{results: resultsOf(find.KindFinding, 1)}
	query, err := find.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles, findings).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, map[find.Kind]int{find.KindCaseFile: 9, find.KindFinding: 1}, countsByKind(result.Items))
}

func TestExecuteNeverLetsOneKindHideTheOthers(t *testing.T) {
	projects := &fakeSource{results: resultsOf(find.KindProject, 100)}
	caseFiles := &fakeSource{results: resultsOf(find.KindCaseFile, 100)}
	findings := &fakeSource{results: resultsOf(find.KindFinding, 100)}
	query, err := find.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles, findings).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Len(t, result.Items, 10)
	assert.Positive(t, countsByKind(result.Items)[find.KindFinding])
	assert.Positive(t, countsByKind(result.Items)[find.KindCaseFile])
}

func TestExecuteAnswersLessThanTheLimitWhenThereIsLess(t *testing.T) {
	projects := &fakeSource{results: resultsOf(find.KindProject, 1)}
	caseFiles := &fakeSource{results: resultsOf(find.KindCaseFile, 2)}
	query, err := find.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Len(t, result.Items, 3)
}

func TestExecuteWithAFullLimitEveryKindStillGetsAnItemWhenTheLimitAllowsIt(t *testing.T) {
	projects := &fakeSource{results: resultsOf(find.KindProject, 5)}
	caseFiles := &fakeSource{results: resultsOf(find.KindCaseFile, 5)}
	findings := &fakeSource{results: resultsOf(find.KindFinding, 5)}
	query, err := find.NewQuery(testTenant, "core", 3)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles, findings).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, map[find.Kind]int{find.KindProject: 1, find.KindCaseFile: 1, find.KindFinding: 1}, countsByKind(result.Items))
}

func TestExecuteFailsWhenASourceFailsInsteadOfAnsweringPartially(t *testing.T) {
	cause := errors.New("search engine down")
	projects := &fakeSource{results: resultsOf(find.KindProject, 1)}
	caseFiles := &fakeSource{err: cause}
	query, err := find.NewQuery(testTenant, "core", 10)
	require.NoError(t, err)

	result, err := find.NewHandler(projects, caseFiles).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Empty(t, result.Items)
}
