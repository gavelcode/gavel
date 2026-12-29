package memberbyemail

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	tenants repositories.TenantRepository
	users   repositories.UserRepository
}

func NewHandler(tenants repositories.TenantRepository, users repositories.UserRepository) *Handler {
	if tenants == nil {
		panic("organization/memberbyemail: tenants repository must not be nil")
	}
	if users == nil {
		panic("organization/memberbyemail: users repository must not be nil")
	}
	return &Handler{tenants: tenants, users: users}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	email, err := uservo.NewEmail(query.Email())
	if err != nil {
		return Result{}, fmt.Errorf("parse email: %w", err)
	}
	found, err := h.users.ByEmail(ctx, query.TenantID(), email)
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	home, err := h.tenants.ByID(ctx, query.TenantID())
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
