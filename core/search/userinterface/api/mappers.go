package api

import (
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/search/application/find"
)

func resultFromQuery(result find.SearchResult) gen.SearchResult {
	mapped := gen.SearchResult{
		Type:       gen.SearchResultType(result.Type),
		Id:         result.ID,
		Title:      result.Title,
		Subtitle:   result.Subtitle,
		ProjectKey: result.ProjectKey,
	}
	if result.CaseFileID != "" {
		caseFileID := result.CaseFileID
		mapped.CaseFileId = &caseFileID
	}
	return mapped
}
