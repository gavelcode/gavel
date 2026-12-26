package deactivateuser

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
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
	userID := cmd.UserID()
	foundUser, err := h.users.ByID(ctx, userID)
	if err != nil {
		return Result{}, fmt.Errorf("find user: %w", err)
	}
	if err := foundUser.Deactivate(cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("deactivate user: %w", err)
	}

	events := foundUser.Events()
	foundUser.ClearEvents()

	if err := h.users.Save(ctx, foundUser); err != nil {
		return Result{}, fmt.Errorf("save user: %w", err)
	}

	return Result{
		UserID: foundUser.ID().String(),
		Events: event.EventsFromDomain(events),
	}, nil
}
