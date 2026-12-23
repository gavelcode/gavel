package searchcasefiles

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("searchcasefiles: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	matches, err := h.finder.Find(ctx, tenantID, query.Text(), query.Limit())
	if err != nil {
		return Result{}, fmt.Errorf("search case files: %w", err)
	}
	return Result{Items: matches}, nil
}
