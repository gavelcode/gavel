package memberbyid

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
		panic("organization/memberbyid: tenants repository must not be nil")
	}
	if users == nil {
		panic("organization/memberbyid: users repository must not be nil")
	}
	return &Handler{tenants: tenants, users: users}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	found, err := h.users.ByID(ctx, query.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	home, err := h.tenants.ByID(ctx, found.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("find the tenant of the member: %w", err)
	}
	return Result{
		UserID:             found.ID().String(),
		TenantID:           found.TenantID().String(),
		Email:              found.Email().String(),
		DisplayName:        found.DisplayName(),
		Role:               found.Role().String(),
		Admitted:           home.Admits(found),
		PersonActive:       found.IsActive(),
		OrganizationActive: home.Status().IsActive(),
		OrganizationName:   home.DisplayName(),
		Pending:            found.IsPending(),
		ActiveSince:        home.AdmittingSince(found),
	}, nil
}
