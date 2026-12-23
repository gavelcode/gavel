package filecoverage

import "context"

type Coverage struct {
	Covered   []int
	Uncovered []int
}

type Fetcher interface {
	Fetch(ctx context.Context, tenantID, caseFileID, filePath string) (*Coverage, error)
}
