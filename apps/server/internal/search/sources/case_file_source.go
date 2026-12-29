package sources

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

var _ find.Source = (*CaseFileSource)(nil)

type CaseFileSource struct {
	caseFiles *searchcasefiles.Handler
}

func NewCaseFileSource(caseFiles *searchcasefiles.Handler) *CaseFileSource {
	if caseFiles == nil {
		panic("search: searchcasefiles handler must not be nil")
	}
	return &CaseFileSource{caseFiles: caseFiles}
}

func (s *CaseFileSource) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]find.SearchResult, error) {
	query, err := searchcasefiles.NewQuery(tenantID.String(), text, limit)
	if err != nil {
		return nil, fmt.Errorf("case file search query: %w", err)
	}
	found, err := s.caseFiles.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search case files: %w", err)
	}
	results := make([]find.SearchResult, 0, len(found.Items))
	for _, match := range found.Items {
		results = append(results, find.SearchResult{
			Type:       find.KindCaseFile,
			ID:         match.ID,
			CommitSHA:  match.CommitSHA,
			Branch:     match.Branch,
			Outcome:    match.Outcome,
			Judged:     match.Judged,
			ProjectKey: match.ProjectKey,
			CaseFileID: match.ID,
		})
	}
	return results, nil
}
