package deactivateuser

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	users repositories.UserRepository
}

func NewHandler(users repositories.UserRepository) *Handler {
	if users == nil {
		panic("organization/deactivateuser: users repository must not be nil")
	}
	return &Handler{users: users}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	var result Result
	err := h.users.ChangeMember(ctx, cmd.TenantID(), cmd.UserID(), func(member *user.User, others uservo.OtherAdministrators) error {
		if err := member.Deactivate(others, cmd.OccurredAt()); err != nil {
			return fmt.Errorf("deactivate user: %w", err)
		}
		events := member.Events()
		member.ClearEvents()
		result = Result{
			UserID:      member.ID().String(),
			Email:       member.Email().String(),
			DisplayName: member.DisplayName(),
			Role:        member.Role().String(),
			IsActive:    member.IsActive(),
			CreatedAt:   member.CreatedAt(),
			Events:      event.EventsFromDomain(events),
		}
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("deactivate the user: %w", err)
	}
	return result, nil
}
