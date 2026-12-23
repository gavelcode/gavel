package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

type Handler struct {
	lister   Finder
	analyses latestanalysis.Finder
}

func NewHandler(lister Finder, analyses latestanalysis.Finder) *Handler {
	if lister == nil {
		panic("query/project/list: lister must not be nil")
	}
	if analyses == nil {
		panic("query/project/list: analyses must not be nil")
	}
	return &Handler{lister: lister, analyses: analyses}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(q.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	items, total, err := h.lister.List(ctx, tenantID, q.Limit(), q.Offset())
	if err != nil {
		return Result{}, err
	}
	completed, err := h.withLatestAnalysis(ctx, tenantID, items)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: completed, Total: total}, nil
}

func (h *Handler) withLatestAnalysis(ctx context.Context, tenantID tenant.TenantID, items []ProjectSummary) ([]ProjectSummary, error) {
	if len(items) == 0 {
		return items, nil
	}
	projectIDs := make([]string, 0, len(items))
	for _, item := range items {
		projectIDs = append(projectIDs, item.ID)
	}
	analyses, err := h.analyses.OfProjects(ctx, tenantID, projectIDs)
	if err != nil {
		return nil, fmt.Errorf("latest analyses: %w", err)
	}
	completed := make([]ProjectSummary, len(items))
	for index, item := range items {
		analysis := analyses[item.ID]
		item.LatestVerdict = analysis.Verdict
		item.TotalFindings = analysis.TotalFindings
		completed[index] = item
	}
	return completed, nil
}
