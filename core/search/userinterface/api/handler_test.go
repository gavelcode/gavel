package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/search/application/find"
	"github.com/usegavel/gavel/core/search/userinterface/api"
)

const (
	testQuery  = "core"
	testTenant = "22222222-2222-2222-2222-222222222222"
)

type asked struct {
	tenantID string
	text     string
	limit    int
}

type fakeSource struct {
	items []find.SearchResult
	err   error
	asks  []asked
}

func (f *fakeSource) Find(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]find.SearchResult, error) {
	f.asks = append(f.asks, asked{tenantID: tenantID.String(), text: text, limit: limit})
	return f.items, f.err
}

func newTestHandler(source *fakeSource) *api.Handler {
	return api.New(api.Deps{
		Search: find.NewHandler(source),
	})
}

func authenticated() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{UserID: "u-1", TenantID: testTenant})
}

func search200(t *testing.T, resp gen.SearchResponseObject) gen.Search200JSONResponse {
	t.Helper()
	jsonResp, ok := resp.(gen.Search200JSONResponse)
	require.True(t, ok)
	return jsonResp
}

func TestSearchWithoutPrincipalIsUnauthorized(t *testing.T) {
	source := &fakeSource{}
	query := testQuery

	resp, err := newTestHandler(source).Search(context.Background(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.Search401JSONResponse)
	assert.True(t, ok)
	assert.Empty(t, source.asks)
}

func TestSearchEmptyQueryReturnsEmptyResults(t *testing.T) {
	source := &fakeSource{}

	resp, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{},
	})

	require.NoError(t, err)
	assert.Empty(t, search200(t, resp).Results)
	assert.Empty(t, source.asks)
}

func TestSearchWhitespaceOnlyQueryReturnsEmptyResults(t *testing.T) {
	source := &fakeSource{}
	query := "   "

	resp, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query},
	})

	require.NoError(t, err)
	assert.Empty(t, search200(t, resp).Results)
	assert.Empty(t, source.asks)
}

func TestSearchReturnsItems(t *testing.T) {
	source := &fakeSource{items: []find.SearchResult{
		{Type: find.KindProject, ID: "1", Title: "Core", Subtitle: "core", ProjectKey: "core"},
		{Type: find.KindFinding, ID: "2", Title: "NP", Subtitle: "a.go:3", ProjectKey: "core", CaseFileID: "c-1"},
	}}
	query := testQuery

	resp, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query},
	})

	require.NoError(t, err)
	results := search200(t, resp).Results
	require.Len(t, results, 2)
	assert.Equal(t, gen.SearchResultType("project"), results[0].Type)
	assert.Equal(t, "Core", results[0].Title)
	assert.Equal(t, "core", results[0].ProjectKey)
	assert.Nil(t, results[0].CaseFileId)
	assert.Equal(t, gen.SearchResultType("finding"), results[1].Type)
	require.NotNil(t, results[1].CaseFileId)
	assert.Equal(t, "c-1", *results[1].CaseFileId)
}

func TestSearchAsksOnlyInsideTheTenantOfThePrincipal(t *testing.T) {
	source := &fakeSource{}
	query := testQuery

	_, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query},
	})

	require.NoError(t, err)
	assert.Equal(t, []asked{{tenantID: testTenant, text: testQuery, limit: 10}}, source.asks)
}

func TestSearchWithCustomLimit(t *testing.T) {
	source := &fakeSource{}
	query := testQuery
	limit := 5

	_, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query, Limit: &limit},
	})

	require.NoError(t, err)
	require.Len(t, source.asks, 1)
	assert.Equal(t, 5, source.asks[0].limit)
}

func TestSearchIgnoresANonPositiveLimit(t *testing.T) {
	source := &fakeSource{}
	query := testQuery
	limit := 0

	_, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query, Limit: &limit},
	})

	require.NoError(t, err)
	require.Len(t, source.asks, 1)
	assert.Equal(t, 10, source.asks[0].limit)
}

func TestSearchSourceError(t *testing.T) {
	source := &fakeSource{err: errors.New("db error")}
	query := testQuery

	resp, err := newTestHandler(source).Search(authenticated(), gen.SearchRequestObject{
		Params: gen.SearchParams{Q: &query},
	})

	require.Error(t, err)
	assert.Nil(t, resp)
}
