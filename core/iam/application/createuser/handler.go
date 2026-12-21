package createuser

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	"github.com/usegavel/gavel/core/iam/domain/repositories"
	"github.com/usegavel/gavel/core/iam/domain/services"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	tenants repositories.TenantRepository
	users   repositories.UserRepository
	hasher  services.PasswordHasher
}

func NewHandler(tenants repositories.TenantRepository, users repositories.UserRepository, hasher services.PasswordHasher) *Handler {
	if tenants == nil {
		panic("iam/createuser: tenants repository must not be nil")
	}
	if users == nil {
		panic("iam/createuser: users repository must not be nil")
	}
	if hasher == nil {
		panic("iam/createuser: password hasher must not be nil")
	}
	return &Handler{tenants: tenants, users: users, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, err
	}
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, err
	}
	role, err := uservo.NewRole(cmd.Role())
	if err != nil {
		return Result{}, err
	}
	foundTenant, err := h.tenants.ByID(ctx, tenantID)
	if err != nil {
		return Result{}, fmt.Errorf("find tenant: %w", err)
	}
	if !foundTenant.Status().IsActive() {
		return Result{}, fmt.Errorf("%w: cannot create user under a suspended tenant", uservo.ErrInvalidUser)
	}

	hash, err := h.hasher.Hash(cmd.PlainPassword())
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}

	displayName, err := uservo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new user: %w", err)
	}
	newUser, err := user.NewUser(tenantID, email, displayName, role, hash, uservo.NewPasswordChange(cmd.MustChangePassword()), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new user: %w", err)
	}

	events := newUser.Events()
	newUser.ClearEvents()

	if err := h.users.Save(ctx, newUser); err != nil {
		return Result{}, fmt.Errorf("save user: %w", err)
	}

	return Result{
		UserID:      newUser.ID().String(),
		TenantID:    newUser.TenantID().String(),
		Email:       newUser.Email().String(),
		DisplayName: newUser.DisplayName(),
		Role:        newUser.Role().String(),
		Events:      event.EventsFromDomain(events),
	}, nil
}
