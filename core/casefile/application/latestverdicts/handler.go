package latestverdicts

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
		panic("latestverdicts: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	if len(query.Commits()) == 0 {
		return Result{}, nil
	}
	verdicts, err := h.finder.LatestVerdicts(ctx, tenantID, query.Commits(), query.WithRulings())
	if err != nil {
		return Result{}, fmt.Errorf("latest verdicts of %d commits: %w", len(query.Commits()), err)
	}
	return Result{Verdicts: verdicts}, nil
}
