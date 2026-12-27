package resetpassword

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
)

type Handler struct {
	members members.Members
	giver   *temporarypassword.Giver
}

func NewHandler(
	organization members.Members, credentials repositories.PasswordCredentialRepository,
	sessions repositories.SessionRepository, hasher services.PasswordHasher,
) *Handler {
	if organization == nil {
		panic("authentication/resetpassword: members must not be nil")
	}
	return &Handler{members: organization, giver: temporarypassword.NewGiver(organization, credentials, sessions, hasher)}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.UserID().Equal(cmd.ActorID()) {
		return Result{}, ErrOwnPassword
	}
	member, err := h.members.ByID(ctx, cmd.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find the person whose password is reset: %w", err)
	}
	if !member.TenantID.Equal(cmd.TenantID()) {
		return Result{}, fmt.Errorf("%w: %s is not of this organization", members.ErrMemberNotFound, cmd.UserID())
	}
	events, err := h.giver.Give(ctx, member, cmd.Temporary(), true, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("give the temporary password: %w", err)
	}
	return Result{UserID: member.UserID.String(), Events: events}, nil
}
