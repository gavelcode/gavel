package adduser

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	"github.com/usegavel/gavel/core/organization/domain/services"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Handler struct {
	tenants repositories.TenantRepository
	users   repositories.UserRepository
}

func NewHandler(tenants repositories.TenantRepository, users repositories.UserRepository) *Handler {
	if tenants == nil {
		panic("organization/adduser: tenants repository must not be nil")
	}
	if users == nil {
		panic("organization/adduser: users repository must not be nil")
	}
	return &Handler{tenants: tenants, users: users}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, fmt.Errorf("parse email: %w", err)
	}
	role, err := uservo.NewRole(cmd.Role())
	if err != nil {
		return Result{}, fmt.Errorf("parse role: %w", err)
	}
	displayName, err := uservo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new user: %w", err)
	}
	foundTenant, err := h.tenants.ByID(ctx, cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("find tenant: %w", err)
	}
	if !foundTenant.Status().IsActive() {
		return Result{}, fmt.Errorf("%w: cannot create user under a suspended tenant", uservo.ErrInvalidUser)
	}
	newUser, err := user.NewPendingUser(foundTenant.ID(), email, displayName, role, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new user: %w", err)
	}
	events := newUser.Events()
	newUser.ClearEvents()
	if err := h.users.Save(ctx, newUser); err != nil {
		return Result{}, fmt.Errorf("save user: %w", err)
	}
	admitted := services.AdmittanceOf(foundTenant, newUser)
	return Result{
		UserID:             newUser.ID().String(),
		TenantID:           newUser.TenantID().String(),
		Email:              newUser.Email().String(),
		DisplayName:        newUser.DisplayName(),
		Role:               newUser.Role().String(),
		Admitted:           admitted.Admits(),
		PersonActive:       newUser.IsActive(),
		OrganizationActive: foundTenant.Status().IsActive(),
		OrganizationName:   foundTenant.DisplayName(),
		Pending:            newUser.IsPending(),
		ActiveSince:        admitted.Since(),
		Events:             event.EventsFromDomain(events),
	}, nil
}
