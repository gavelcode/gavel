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
	completed, err := WithLatestAnalysis(ctx, h.analyses, tenantID, items)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: completed, Total: total}, nil
}
