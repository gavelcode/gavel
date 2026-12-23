package getbykey

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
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

func (h *Handler) Execute(ctx context.Context, q Query) (*ProjectDetail, error) {
	tenantID, err := tenant.ParseTenantID(q.TenantID())
	if err != nil {
		return nil, fmt.Errorf("tenant id: %w", err)
	}
	found, err := h.getter.GetByKey(ctx, tenantID, q.Key())
	if err != nil {
		return nil, fmt.Errorf("find project: %w", err)
	}
	detail := *found
	detail.SeverityCounts = map[string]int{}
	analyses, err := h.analyses.OfProjects(ctx, tenantID, []string{detail.ID})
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
