package sources

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	"github.com/usegavel/gavel/core/search/application/find"
)

var _ find.Source = (*ProjectSource)(nil)

type ProjectSource struct {
	projects *searchprojects.Handler
}

func NewProjectSource(projects *searchprojects.Handler) *ProjectSource {
	if projects == nil {
		panic("search: searchprojects handler must not be nil")
	}
	return &ProjectSource{projects: projects}
}

func (s *ProjectSource) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]find.SearchResult, error) {
	query, err := searchprojects.NewQuery(tenantID.String(), text, limit)
	if err != nil {
		return nil, fmt.Errorf("project search query: %w", err)
	}
	found, err := s.projects.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search projects: %w", err)
	}
	results := make([]find.SearchResult, 0, len(found.Items))
	for _, match := range found.Items {
		results = append(results, find.SearchResult{
			Type:       find.KindProject,
			ID:         match.ID,
			Title:      match.Name,
			Subtitle:   match.Key,
			ProjectKey: match.Key,
		})
	}
	return results, nil
}
