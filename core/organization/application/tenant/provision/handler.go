package provision

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/services"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Handler struct {
	provisioner services.TenantProvisioner
}

func NewHandler(provisioner services.TenantProvisioner) *Handler {
	if provisioner == nil {
		panic("organization/tenant/provision: provisioner must not be nil")
	}
	return &Handler{provisioner: provisioner}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.Slug())
	if err != nil {
		return Result{}, fmt.Errorf("parse tenant slug: %w", err)
	}
	email, err := uservo.NewEmail(cmd.AdminEmail())
	if err != nil {
		return Result{}, fmt.Errorf("parse admin email: %w", err)
	}
	displayName, err := tenantvo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new tenant: %w", err)
	}
	newTenant, err := tenant.NewTenant(slug, displayName, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new tenant: %w", err)
	}
	adminName, err := uservo.NewDisplayName(cmd.AdminDisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new admin user: %w", err)
	}
	adminUser, err := user.NewPendingUser(newTenant.ID(), email, adminName, uservo.RoleAdmin, cmd.OccurredAt())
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
	admitted := services.AdmittanceOf(newTenant, adminUser)
	return Result{
		TenantID:                newTenant.ID().String(),
		AdminUserID:             adminUser.ID().String(),
		AdminRole:               adminUser.Role().String(),
		AdminAdmitted:           admitted.Admits(),
		AdminPersonActive:       adminUser.IsActive(),
		AdminOrganizationActive: newTenant.Status().IsActive(),
		AdminPending:            adminUser.IsPending(),
		AdminActiveSince:        admitted.Since(),
		Events:                  events,
	}, nil
}
