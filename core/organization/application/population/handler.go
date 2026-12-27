package population

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
)

type Handler struct {
	tenants repositories.TenantRepository
	users   repositories.UserRepository
}

func NewHandler(tenants repositories.TenantRepository, users repositories.UserRepository) *Handler {
	if tenants == nil {
		panic("organization/population: tenants repository must not be nil")
	}
	if users == nil {
		panic("organization/population: users repository must not be nil")
	}
	return &Handler{tenants: tenants, users: users}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	home, err := h.tenants.BySlug(ctx, query.Slug())
	if err != nil {
		return Result{}, fmt.Errorf("find the organization: %w", err)
	}
	members, err := h.users.CountByTenant(ctx, home.ID())
	if err != nil {
		return Result{}, fmt.Errorf("count the people of the organization: %w", err)
	}
	return Result{TenantID: home.ID().String(), Members: members}, nil
}
