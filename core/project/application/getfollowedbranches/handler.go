package getfollowedbranches

import (
	"context"
	"fmt"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("getfollowedbranches: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, q Query) (Result, error) {
	followed, err := h.finder.FollowedBranchesOf(ctx, q.TenantID(), q.ProjectIDs())
	if err != nil {
		return Result{}, fmt.Errorf("followed branches: %w", err)
	}
	return Result{Followed: followed}, nil
}
