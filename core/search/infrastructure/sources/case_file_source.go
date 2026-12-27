package sources

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/search/application/find"
)

const shortCommitLength = 7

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
		outcome := match.Outcome
		if outcome == "" {
			outcome = "pending"
		}
		results = append(results, find.SearchResult{
			Type:       find.KindCaseFile,
			ID:         match.ID,
			Title:      shortCommit(match.CommitSHA),
			Subtitle:   match.Branch + " · " + outcome,
			ProjectKey: match.ProjectKey,
			CaseFileID: match.ID,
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
