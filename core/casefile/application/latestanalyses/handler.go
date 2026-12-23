package latestanalyses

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
		panic("latestanalyses: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	if len(query.ProjectIDs()) == 0 {
		return Result{Analyses: map[string]Analysis{}}, nil
	}
	analyses, err := h.finder.LatestAnalyses(ctx, tenantID, query.ProjectIDs())
	if err != nil {
		return Result{}, fmt.Errorf("latest analyses of %d projects: %w", len(query.ProjectIDs()), err)
	}
	return Result{Analyses: analyses}, nil
}
