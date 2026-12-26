package changepassword

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	credentials repositories.PasswordCredentialRepository
	sessions    repositories.SessionRepository
	hasher      services.PasswordHasher
}

func NewHandler(credentials repositories.PasswordCredentialRepository, sessions repositories.SessionRepository, hasher services.PasswordHasher) *Handler {
	if credentials == nil {
		panic("authentication/changepassword: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/changepassword: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/changepassword: password hasher must not be nil")
	}
	return &Handler{credentials: credentials, sessions: sessions, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	credential, err := h.credentials.ByUserID(ctx, cmd.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find password credential: %w", err)
	}

	ok, err := h.hasher.Verify(ctx, cmd.Change().Current(), credential.Hash())
	if err != nil {
		return Result{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return Result{}, ErrCurrentPasswordWrong
	}

	newHash, err := h.hasher.Hash(ctx, cmd.Change().New())
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}
	if err := credential.Change(newHash, cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("change password: %w", err)
	}

	events := credential.Events()
	credential.ClearEvents()

	if err := h.credentials.Save(ctx, credential); err != nil {
		return Result{}, fmt.Errorf("save password credential: %w", err)
	}
	if err := h.sessions.DeleteAllForUser(ctx, cmd.UserID()); err != nil {
		return Result{}, fmt.Errorf("delete sessions: %w", err)
	}

	return Result{
		UserID: cmd.UserID().String(),
		Events: event.EventsFromDomain(events),
	}, nil
}
