package search

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	"github.com/usegavel/gavel/core/supporting/application/search"
)

var _ search.Source = (*ProjectSource)(nil)

type ProjectSource struct {
	projects *searchprojects.Handler
}

func NewProjectSource(projects *searchprojects.Handler) *ProjectSource {
	if projects == nil {
		panic("search: searchprojects handler must not be nil")
	}
	return &ProjectSource{projects: projects}
}

func (s *ProjectSource) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]search.SearchResult, error) {
	query, err := searchprojects.NewQuery(tenantID.String(), text, limit)
	if err != nil {
		return nil, fmt.Errorf("project search query: %w", err)
	}
	found, err := s.projects.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search projects: %w", err)
	}
	results := make([]search.SearchResult, 0, len(found.Items))
	for _, match := range found.Items {
		results = append(results, search.SearchResult{
			Type:     "project",
			ID:       match.ID,
			Title:    match.Name,
			Subtitle: match.Key,
			URL:      "/projects/" + match.Key,
		})
	}
	return results, nil
}
