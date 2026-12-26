package search

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/search"
)

const shortCommitLength = 7

var _ search.Source = (*CaseFileSource)(nil)

type CaseFileSource struct {
	caseFiles *searchcasefiles.Handler
}

func NewCaseFileSource(caseFiles *searchcasefiles.Handler) *CaseFileSource {
	if caseFiles == nil {
		panic("search: searchcasefiles handler must not be nil")
	}
	return &CaseFileSource{caseFiles: caseFiles}
}

func (s *CaseFileSource) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]search.SearchResult, error) {
	query, err := searchcasefiles.NewQuery(tenantID.String(), text, limit)
	if err != nil {
		return nil, fmt.Errorf("case file search query: %w", err)
	}
	found, err := s.caseFiles.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search case files: %w", err)
	}
	results := make([]search.SearchResult, 0, len(found.Items))
	for _, match := range found.Items {
		outcome := match.Outcome
		if outcome == "" {
			outcome = "pending"
		}
		results = append(results, search.SearchResult{
			Type:     "casefile",
			ID:       match.ID,
			Title:    shortCommit(match.CommitSHA),
			Subtitle: match.Branch + " · " + outcome,
			URL:      "/casefiles/" + match.ID,
		})
	}
	return results, nil
}

func shortCommit(commitSHA string) string {
	if len(commitSHA) <= shortCommitLength {
		return commitSHA
	}
	return commitSHA[:shortCommitLength]
}
