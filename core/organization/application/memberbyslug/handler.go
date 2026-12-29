package memberbyslug

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	tenants repositories.TenantRepository
	users   repositories.UserRepository
}

func NewHandler(tenants repositories.TenantRepository, users repositories.UserRepository) *Handler {
	if tenants == nil {
		panic("organization/memberbyslug: tenants repository must not be nil")
	}
	if users == nil {
		panic("organization/memberbyslug: users repository must not be nil")
	}
	return &Handler{tenants: tenants, users: users}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	slug, err := tenantvo.NewSlug(query.TenantSlug())
	if err != nil {
		return Result{}, fmt.Errorf("parse tenant slug: %w", err)
	}
	email, err := uservo.NewEmail(query.Email())
	if err != nil {
		return Result{}, fmt.Errorf("parse email: %w", err)
	}
	foundTenant, err := h.tenants.BySlug(ctx, slug)
	if err != nil {
		return Result{}, fmt.Errorf("find tenant: %w", err)
	}
	found, err := h.users.ByEmail(ctx, foundTenant.ID(), email)
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	return Result{
		UserID:             found.ID().String(),
		TenantID:           found.TenantID().String(),
		Email:              found.Email().String(),
		DisplayName:        found.DisplayName(),
		Role:               found.Role().String(),
		Admitted:           foundTenant.Admits(found),
		PersonActive:       found.IsActive(),
		OrganizationActive: foundTenant.Status().IsActive(),
		OrganizationName:   foundTenant.DisplayName(),
		Pending:            found.IsPending(),
		ActiveSince:        foundTenant.AdmittingSince(found),
	}, nil
}
