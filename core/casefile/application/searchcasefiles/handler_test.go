package searchcasefiles_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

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

func TestNewQueryKeepsWhatItWasGiven(t *testing.T) {
	query, err := searchcasefiles.NewQuery(testTenant, "core", 5)

	require.NoError(t, err)
	assert.Equal(t, testTenant, query.TenantID())
	assert.Equal(t, "core", query.Text())
	assert.Equal(t, 5, query.Limit())
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { searchcasefiles.NewHandler(nil) })
}

func TestExecuteAsksTheFinderInsideTheTenant(t *testing.T) {
	finder := &fakeFinder{matches: []searchcasefiles.Match{{ID: "c-1", CommitSHA: "abc1234def", Branch: "main", Outcome: "passed"}}}
	query, err := searchcasefiles.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	result, err := searchcasefiles.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, finder.matches, result.Items)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, "core", finder.text)
	assert.Equal(t, 7, finder.limit)
}

func TestExecuteRejectsATenantThatIsNotAnId(t *testing.T) {
	finder := &fakeFinder{}
	query, err := searchcasefiles.NewQuery("not-a-tenant", "core", 7)
	require.NoError(t, err)

	_, err = searchcasefiles.NewHandler(finder).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Zero(t, finder.calls)
}

func TestExecuteSaysWhatItWasDoingWhenTheFinderFails(t *testing.T) {
	cause := errors.New("database down")
	query, err := searchcasefiles.NewQuery(testTenant, "core", 7)
	require.NoError(t, err)

	_, err = searchcasefiles.NewHandler(&fakeFinder{err: cause}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "search case files")
}
