package getprojectids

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
		panic("getprojectids: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectIDs, err := h.finder.ProjectIDsOf(ctx, tenantID, query.Gavelspace())
	if err != nil {
		return Result{}, fmt.Errorf("project ids of gavelspace %s: %w", query.Gavelspace(), err)
	}
	return Result{ProjectIDs: projectIDs}, nil
}
