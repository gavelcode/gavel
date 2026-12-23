package getkeys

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
		panic("getkeys: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(q.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectIDs := q.ProjectIDs()
	if len(projectIDs) == 0 {
		return Result{Keys: map[string]string{}}, nil
	}
	keys, err := h.finder.KeysOf(ctx, tenantID, projectIDs)
	if err != nil {
		return Result{}, fmt.Errorf("project keys: %w", err)
	}
	return Result{Keys: keys}, nil
}
