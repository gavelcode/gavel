package sources

import (
	"context"
	"fmt"
	"strconv"

	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/search/application/find"
)

var _ find.Source = (*FindingSource)(nil)

type FindingSource struct {
	findings *searchfindings.Handler
}

func NewFindingSource(findings *searchfindings.Handler) *FindingSource {
	if findings == nil {
		panic("search: searchfindings handler must not be nil")
	}
	return &FindingSource{findings: findings}
}

func (s *FindingSource) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]find.SearchResult, error) {
	query, err := searchfindings.NewQuery(tenantID.String(), text, limit)
	if err != nil {
		return nil, fmt.Errorf("finding search query: %w", err)
	}
	found, err := s.findings.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search findings: %w", err)
	}
	results := make([]find.SearchResult, 0, len(found.Items))
	for _, match := range found.Items {
		results = append(results, find.SearchResult{
			Type:       find.KindFinding,
			ID:         match.ID,
			Title:      match.RuleID,
			Subtitle:   match.FilePath + ":" + strconv.Itoa(match.Line),
			ProjectKey: match.ProjectKey,
			CaseFileID: match.CaseFileID,
		})
	}
	return results, nil
}
