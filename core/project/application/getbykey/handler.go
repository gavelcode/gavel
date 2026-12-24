package getbykey

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

type Handler struct {
	getter   Finder
	analyses latestanalysis.Finder
}

func NewHandler(getter Finder, analyses latestanalysis.Finder) *Handler {
	if getter == nil {
		panic("query/project/getbykey: getter must not be nil")
	}
	if analyses == nil {
		panic("query/project/getbykey: analyses must not be nil")
	}
	return &Handler{getter: getter, analyses: analyses}
}

func (h *Handler) Execute(ctx context.Context, query Query) (*ProjectDetail, error) {
	found, err := h.getter.GetByKey(ctx, query.TenantID(), query.Key())
	if err != nil {
		return nil, fmt.Errorf("find project: %w", err)
	}
	detail := *found
	detail.SeverityCounts = map[string]int{}
	analyses, err := h.analyses.OfProjects(ctx, query.TenantID(), []latestanalysis.Followed{{ProjectID: detail.ID, Branch: detail.DefaultBranch}})
	if err != nil {
		return nil, fmt.Errorf("latest analysis: %w", err)
	}
	analysis := analyses[detail.ID]
	detail.LatestVerdict = analysis.Verdict
	detail.TotalFindings = analysis.TotalFindings
	for severity, count := range analysis.SeverityCounts {
		detail.SeverityCounts[severity] = count
	}
	return &detail, nil
}
