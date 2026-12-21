package search

import (
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	searchquery "github.com/usegavel/gavel/core/supporting/application/search"
)

func resultFromQuery(result searchquery.SearchResult) gen.SearchResult {
	return gen.SearchResult{
		Type:     result.Type,
		Id:       result.ID,
		Title:    result.Title,
		Subtitle: result.Subtitle,
		Url:      result.URL,
	}
}
