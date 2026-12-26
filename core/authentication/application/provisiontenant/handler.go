package provisiontenant

import (
	"context"
	"fmt"

	authservices "github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	orgservices "github.com/usegavel/gavel/core/organization/domain/services"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

var adminPasswordChange = uservo.PasswordChangeRequired

type Handler struct {
	provisioner orgservices.TenantProvisioner
	hasher      authservices.PasswordHasher
}

func NewHandler(provisioner orgservices.TenantProvisioner, hasher authservices.PasswordHasher) *Handler {
	if provisioner == nil {
		panic("authentication/provisiontenant: provisioner must not be nil")
	}
	if hasher == nil {
		panic("authentication/provisiontenant: password hasher must not be nil")
	}
	return &Handler{provisioner: provisioner, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.Slug())
	if err != nil {
		return Result{}, err
	}
	email, err := uservo.NewEmail(cmd.AdminEmail())
	if err != nil {
		return Result{}, err
	}
	displayName, err := tenantvo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new tenant: %w", err)
	}
	newTenant, err := tenant.NewTenant(slug, displayName, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new tenant: %w", err)
	}
	hash, err := h.hasher.Hash(cmd.AdminPassword())
	if err != nil {
		return Result{}, fmt.Errorf("hash admin password: %w", err)
	}
	adminName, err := uservo.NewDisplayName(cmd.AdminDisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new admin user: %w", err)
	}
	adminUser, err := user.NewUser(
		newTenant.ID(), email, adminName, uservo.RoleAdmin, hash, adminPasswordChange, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new admin user: %w", err)
	}

	tenantEvents := newTenant.Events()
	newTenant.ClearEvents()
	userEvents := adminUser.Events()
	adminUser.ClearEvents()

	if err := h.provisioner.Provision(ctx, newTenant, adminUser); err != nil {
		return Result{}, fmt.Errorf("provision tenant: %w", err)
	}

	events := append(event.EventsFromDomain(tenantEvents), event.EventsFromDomain(userEvents)...)
	return Result{
		TenantID:    newTenant.ID().String(),
		AdminUserID: adminUser.ID().String(),
		Events:      events,
	}, nil
}
