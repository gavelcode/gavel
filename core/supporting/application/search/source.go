package search

import "context"

type Source interface {
	Find(ctx context.Context, tenantID, text string, limit int) ([]SearchResult, error)
}
