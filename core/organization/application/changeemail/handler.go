package changeemail

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Handler struct {
	tenants repositories.TenantRepository
	users   repositories.UserRepository
}

func NewHandler(tenants repositories.TenantRepository, users repositories.UserRepository) *Handler {
	if tenants == nil {
		panic("organization/changeemail: tenants repository must not be nil")
	}
	if users == nil {
		panic("organization/changeemail: users repository must not be nil")
	}
	return &Handler{tenants: tenants, users: users}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	home, err := h.tenants.BySlug(ctx, cmd.TenantSlug())
	if err != nil {
		return Result{}, fmt.Errorf("find the organization of the person: %w", err)
	}
	member, err := h.users.ByEmail(ctx, home.ID(), cmd.Current())
	if err != nil {
		return Result{}, fmt.Errorf("find the person whose email changes: %w", err)
	}
	if err := member.ChangeEmail(cmd.Next(), cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("change the email: %w", err)
	}
	events := member.Events()
	member.ClearEvents()
	if len(events) == 0 {
		return Result{
			UserID:   member.ID().String(),
			TenantID: member.TenantID().String(),
			Email:    member.Email().String(),
		}, nil
	}
	if err := h.users.Save(ctx, member); err != nil {
		return Result{}, fmt.Errorf("save the person with their new email: %w", err)
	}
	return Result{
		UserID:   member.ID().String(),
		TenantID: member.TenantID().String(),
		Email:    member.Email().String(),
		Changed:  true,
		Events:   event.EventsFromDomain(events),
	}, nil
}
