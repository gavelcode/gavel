package provision

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	"github.com/usegavel/gavel/core/iam/domain/services"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

const adminMustChangePassword = true

type Handler struct {
	provisioner services.TenantProvisioner
	hasher      services.PasswordHasher
}

func NewHandler(provisioner services.TenantProvisioner, hasher services.PasswordHasher) *Handler {
	if provisioner == nil {
		panic("iam/tenant/provision: provisioner must not be nil")
	}
	if hasher == nil {
		panic("iam/tenant/provision: password hasher must not be nil")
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
	newTenant, err := tenant.NewTenant(slug, cmd.DisplayName(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new tenant: %w", err)
	}
	hash, err := h.hasher.Hash(cmd.AdminPassword())
	if err != nil {
		return Result{}, fmt.Errorf("hash admin password: %w", err)
	}
	adminUser, err := user.NewUser(
		newTenant.ID(), email, cmd.AdminDisplayName(), uservo.RoleAdmin, hash, adminMustChangePassword, cmd.OccurredAt())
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
