package search

import (
	"context"
	"fmt"
	"strconv"

	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/search"
)

var _ search.Source = (*FindingSource)(nil)

type FindingSource struct {
	findings *searchfindings.Handler
}

func NewFindingSource(findings *searchfindings.Handler) *FindingSource {
	if findings == nil {
		panic("search: searchfindings handler must not be nil")
	}
	return &FindingSource{findings: findings}
}

func (s *FindingSource) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]search.SearchResult, error) {
	query, err := searchfindings.NewQuery(tenantID.String(), text, limit)
	if err != nil {
		return nil, fmt.Errorf("finding search query: %w", err)
	}
	found, err := s.findings.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search findings: %w", err)
	}
	results := make([]search.SearchResult, 0, len(found.Items))
	for _, match := range found.Items {
		results = append(results, search.SearchResult{
			Type:     "finding",
			ID:       match.ID,
			Title:    match.RuleID,
			Subtitle: match.FilePath + ":" + strconv.Itoa(match.Line),
			URL:      "/casefiles/" + match.CaseFileID,
		})
	}
	return results, nil
}
