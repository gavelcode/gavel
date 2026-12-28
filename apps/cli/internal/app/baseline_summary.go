package app

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/projects"
)

type BaselineSummary struct {
	baselines *getbaseline.Handler
}

func NewBaselineSummary(baselines *getbaseline.Handler) BaselineSummary {
	return BaselineSummary{baselines: baselines}
}

func (summary BaselineSummary) CountsOf(ctx context.Context, tenantID, projectID string) (projects.BaselineCounts, error) {
	query, err := getbaseline.NewQuery(tenantID, projectID, "")
	if err != nil {
		return projects.BaselineCounts{}, fmt.Errorf("baseline query: %w", err)
	}
	reference, err := summary.baselines.Execute(ctx, query)
	if err != nil {
		return projects.BaselineCounts{}, fmt.Errorf("get baseline: %w", err)
	}
	return projects.BaselineCounts{
		Findings:        len(reference.Fingerprints),
		Violations:      len(reference.ArchIDs),
		Known:           reference.HasPrevious,
		FindingsKnown:   reference.FindingsKnown,
		ViolationsKnown: reference.ArchKnown,
	}, nil
}
