package changepassword

import (
	"context"
	"fmt"

	orgrepos "github.com/usegavel/gavel/core/organization/domain/repositories"

	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	users    orgrepos.UserRepository
	sessions authrepos.SessionRepository
	hasher   services.PasswordHasher
}

func NewHandler(users orgrepos.UserRepository, sessions authrepos.SessionRepository, hasher services.PasswordHasher) *Handler {
	if users == nil {
		panic("authentication/changepassword: users repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/changepassword: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/changepassword: password hasher must not be nil")
	}
	return &Handler{users: users, sessions: sessions, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	userID := cmd.UserID()
	foundUser, err := h.users.ByID(ctx, userID)
	if err != nil {
		return Result{}, fmt.Errorf("find user: %w", err)
	}

	ok, err := h.hasher.Verify(cmd.CurrentPassword(), foundUser.PasswordHash())
	if err != nil {
		return Result{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return Result{}, ErrCurrentPasswordWrong
	}

	newHash, err := h.hasher.Hash(cmd.NewPassword())
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}
	if err := foundUser.ChangePassword(newHash, cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("change password: %w", err)
	}

	events := foundUser.Events()
	foundUser.ClearEvents()

	if err := h.users.Save(ctx, foundUser); err != nil {
		return Result{}, fmt.Errorf("save user: %w", err)
	}
	if err := h.sessions.DeleteAllForUser(ctx, foundUser.ID()); err != nil {
		return Result{}, fmt.Errorf("delete sessions: %w", err)
	}

	return Result{
		UserID: foundUser.ID().String(),
		Events: event.EventsFromDomain(events),
	}, nil
}
