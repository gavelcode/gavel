package app

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
)

type BaselineSummary struct {
	baselines *getbaseline.Handler
}

func NewBaselineSummary(baselines *getbaseline.Handler) BaselineSummary {
	return BaselineSummary{baselines: baselines}
}

func (summary BaselineSummary) CountsOf(ctx context.Context, tenantID, projectID string) (findings, violations int, err error) {
	query, err := getbaseline.NewQuery(tenantID, projectID, "")
	if err != nil {
		return 0, 0, fmt.Errorf("baseline query: %w", err)
	}
	known, err := summary.baselines.Execute(ctx, query)
	if err != nil {
		return 0, 0, fmt.Errorf("get baseline: %w", err)
	}
	return len(known.Fingerprints), len(known.ArchIDs), nil
}
