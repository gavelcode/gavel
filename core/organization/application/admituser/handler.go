package admituser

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
		panic("organization/admituser: users repository must not be nil")
	}
	return &Handler{users: users}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	var result Result
	err := h.users.ChangeMember(ctx, cmd.TenantID(), cmd.UserID(), func(member *user.User, _ uservo.OtherAdministrators) error {
		if err := member.Admit(cmd.OccurredAt()); err != nil {
			return fmt.Errorf("admit: %w", err)
		}
		result = Result{UserID: member.ID().String(), Events: event.EventsFromDomain(member.Events())}
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("admit the person: %w", err)
	}
	return result, nil
}
