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

type HandlerOption func(*Handler)

func WithLatestAnalysis(analyses latestanalysis.Finder) HandlerOption {
	return func(h *Handler) { h.analyses = analyses }
}

func NewHandler(getter Finder, opts ...HandlerOption) *Handler {
	if getter == nil {
		panic("query/project/getbykey: getter must not be nil")
	}
	h := &Handler{getter: getter}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

func (h *Handler) Execute(ctx context.Context, q Query) (*ProjectDetail, error) {
	tenantID, err := tenant.ParseTenantID(q.TenantID())
	if err != nil {
		return nil, fmt.Errorf("tenant id: %w", err)
	}
	found, err := h.getter.GetByKey(ctx, tenantID, q.Key())
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	detail := *found
	detail.SeverityCounts = map[string]int{}
	if h.analyses == nil {
		return &detail, nil
	}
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
