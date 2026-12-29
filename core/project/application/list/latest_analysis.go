package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

func WithLatestAnalysis(ctx context.Context, analyses latestanalysis.Finder, tenantID tenant.TenantID, items []ProjectSummary) ([]ProjectSummary, error) {
	if len(items) == 0 {
		return items, nil
	}
	followed := make([]latestanalysis.Followed, 0, len(items))
	for _, item := range items {
		followed = append(followed, latestanalysis.Followed{ProjectID: item.ID, Branch: item.DefaultBranch})
	}
	latest, err := analyses.OfProjects(ctx, tenantID, followed)
	if err != nil {
		return nil, fmt.Errorf("latest analyses: %w", err)
	}
	completed := make([]ProjectSummary, len(items))
	for index, item := range items {
		analysis, analysed := latest[item.ID]
		item.LatestVerdict = analysis.Verdict
		item.AnalysedBranch = analysis.OtherBranch()
		item.JudgedByGate = analysis.JudgedByGate
		item.TotalFindings = analysis.TotalFindings
		if !analysed {
			none := 0
			item.TotalFindings = &none
		}
		completed[index] = item
	}
	return completed, nil
}
