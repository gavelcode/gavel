package casefileanalyses

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

var _ latestanalysis.Finder = (*Resolver)(nil)

type Resolver struct {
	analyses *latestanalyses.Handler
}

func New(analyses *latestanalyses.Handler) *Resolver {
	if analyses == nil {
		panic("casefileanalyses: latestanalyses handler must not be nil")
	}
	return &Resolver{analyses: analyses}
}

func (r *Resolver) OfProjects(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]latestanalysis.Analysis, error) {
	query, err := latestanalyses.NewQuery(tenantID.String(), projectIDs)
	if err != nil {
		return nil, fmt.Errorf("latest analyses query: %w", err)
	}
	result, err := r.analyses.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("latest analyses of the projects: %w", err)
	}
	translated := make(map[string]latestanalysis.Analysis, len(result.Analyses))
	for projectID, analysis := range result.Analyses {
		translated[projectID] = latestanalysis.Analysis{
			Verdict:        analysis.Verdict,
			TotalFindings:  analysis.TotalFindings,
			SeverityCounts: analysis.SeverityCounts,
		}
	}
	return translated, nil
}
