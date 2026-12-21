package activate

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/repositories"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	tenants repositories.TenantRepository
}

func NewHandler(tenants repositories.TenantRepository) *Handler {
	if tenants == nil {
		panic("iam/tenant/activate: tenants repository must not be nil")
	}
	return &Handler{tenants: tenants}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, err
	}
	foundTenant, err := h.tenants.ByID(ctx, tenantID)
	if err != nil {
		return Result{}, fmt.Errorf("find tenant: %w", err)
	}
	if err := foundTenant.Activate(cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("activate tenant: %w", err)
	}
	events := foundTenant.Events()
	foundTenant.ClearEvents()
	if err := h.tenants.Save(ctx, foundTenant); err != nil {
		return Result{}, fmt.Errorf("save tenant: %w", err)
	}
	return Result{
		TenantID: foundTenant.ID().String(),
		Events:   event.EventsFromDomain(events),
	}, nil
}
