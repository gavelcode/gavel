package search_test

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/search"
)

type asked struct {
	tenantID string
	text     string
	limit    int
}

type fakeSource struct {
	results []search.SearchResult
	err     error
	asks    []asked
}

func (f *fakeSource) Find(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]search.SearchResult, error) {
	f.asks = append(f.asks, asked{tenantID: tenantID.String(), text: text, limit: limit})
	if f.err != nil {
		return nil, f.err
	}
	if limit < len(f.results) {
		return f.results[:limit], nil
	}
	return f.results, nil
}
