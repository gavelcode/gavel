package changemember

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Handler struct {
	users repositories.UserRepository
}

func NewHandler(users repositories.UserRepository) *Handler {
	if users == nil {
		panic("organization/changemember: users repository must not be nil")
	}
	return &Handler{users: users}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	var result Result
	err := h.users.ChangeMember(ctx, cmd.TenantID(), cmd.UserID(), func(member *user.User, others uservo.OtherAdministrators) error {
		if err := member.CheckMayChange(cmd.Asker(), cmd.RoleAsked(), cmd.ActiveAsked()); err != nil {
			return fmt.Errorf("change the member: %w", err)
		}
		if err := apply(member, others, cmd); err != nil {
			return err
		}
		result = Result{
			UserID:      member.ID().String(),
			Email:       member.Email().String(),
			DisplayName: member.DisplayName(),
			Role:        member.Role().String(),
			IsActive:    member.IsActive(),
			Pending:     member.IsPending(),
			CreatedAt:   member.CreatedAt(),
			Events:      event.EventsFromDomain(member.Events()),
		}
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("change the member: %w", err)
	}
	return result, nil
}

func apply(member *user.User, others uservo.OtherAdministrators, cmd Command) error {
	active, stateAsked := cmd.Active()
	if stateAsked && active && !member.IsActive() {
		if err := member.Reactivate(cmd.OccurredAt()); err != nil {
			return fmt.Errorf("activate: %w", err)
		}
	}
	if role, asked := cmd.Role(); asked {
		if err := member.ChangeRole(role, others, cmd.OccurredAt()); err != nil {
			return fmt.Errorf("change role: %w", err)
		}
	}
	if stateAsked && !active && member.IsActive() {
		if err := member.Deactivate(others, cmd.OccurredAt()); err != nil {
			return fmt.Errorf("deactivate: %w", err)
		}
	}
	return nil
}
