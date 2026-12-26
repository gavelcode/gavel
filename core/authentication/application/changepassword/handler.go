package changepassword

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/passwordcheck"

	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	credentials repositories.PasswordCredentialRepository
	sessions    repositories.SessionRepository
	hasher      services.PasswordHasher
	checker     *passwordcheck.Checker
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
	return &Handler{credentials: credentials, sessions: sessions, hasher: hasher, checker: passwordcheck.NewChecker(credentials, hasher)}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	checked, err := h.checker.Check(ctx, cmd.UserID(), cmd.Change().Current(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("check the current password: %w", err)
	}
	if checked.Result() != passwordcheck.RightPassword {
		return Result{}, ErrCurrentPasswordWrong
	}
	credential := checked.Credential()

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
