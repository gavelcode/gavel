package create

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/iam/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	tenants repositories.TenantRepository
}

func NewHandler(tenants repositories.TenantRepository) *Handler {
	if tenants == nil {
		panic("iam/tenant/create: tenants repository must not be nil")
	}
	return &Handler{tenants: tenants}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.Slug())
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

	events := newTenant.Events()
	newTenant.ClearEvents()

	if err := h.tenants.Save(ctx, newTenant); err != nil {
		return Result{}, fmt.Errorf("save tenant: %w", err)
	}

	return Result{
		TenantID:    newTenant.ID().String(),
		Slug:        newTenant.Slug().String(),
		DisplayName: newTenant.DisplayName(),
		Events:      event.EventsFromDomain(events),
	}, nil
}
