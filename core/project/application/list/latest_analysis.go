package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

func WithLatestAnalysis(ctx context.Context, analyses latestanalysis.Finder, tenantID tenant.TenantID, items []ProjectSummary) ([]ProjectSummary, error) {
	if len(items) == 0 {
		return items, nil
	}
	projectIDs := make([]string, 0, len(items))
	for _, item := range items {
		projectIDs = append(projectIDs, item.ID)
	}
	latest, err := analyses.OfProjects(ctx, tenantID, projectIDs)
	if err != nil {
		return nil, fmt.Errorf("latest analyses: %w", err)
	}
	completed := make([]ProjectSummary, len(items))
	for index, item := range items {
		analysis := latest[item.ID]
		item.LatestVerdict = analysis.Verdict
		item.TotalFindings = analysis.TotalFindings
		completed[index] = item
	}
	return completed, nil
}
