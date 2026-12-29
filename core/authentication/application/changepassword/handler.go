package changepassword

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/passwordcheck"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/platform/application/event"
	domainevent "github.com/usegavel/gavel/core/platform/domain/event"
)

const maxWriteTries = 20

type Handler struct {
	credentials repositories.PasswordCredentialRepository
	sessions    repositories.SessionRepository
	hasher      services.PasswordHasher
	checker     *passwordcheck.Checker
	logger      *slog.Logger
}

func NewHandler(credentials repositories.PasswordCredentialRepository, sessions repositories.SessionRepository, hasher services.PasswordHasher, now func() time.Time, logger *slog.Logger) *Handler {
	if credentials == nil {
		panic("authentication/changepassword: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/changepassword: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/changepassword: password hasher must not be nil")
	}
	if logger == nil {
		panic("authentication/changepassword: logger must not be nil")
	}
	return &Handler{credentials: credentials, sessions: sessions, hasher: hasher, checker: passwordcheck.NewChecker(credentials, hasher, now), logger: logger}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	checked, err := h.checker.Check(ctx, cmd.UserID(), cmd.Change().Current())
	if err != nil {
		return Result{}, fmt.Errorf("check the current password: %w", err)
	}
	if checked.Result() != passwordcheck.RightPassword {
		return Result{}, ErrCurrentPasswordWrong
	}
	verified := checked.Credential()
	verifiedHash := verified.Hash()

	newHash, err := h.hasher.Hash(ctx, cmd.Change().New())
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}

	events, err := h.apply(ctx, cmd, verifiedHash, newHash)
	if err != nil {
		return Result{}, err
	}
	if err := h.sessions.DeleteAllForUser(ctx, cmd.UserID()); err != nil {
		h.logger.WarnContext(ctx, "end the sessions of the person after the password changed; the sessions opened before the change are refused anyway", "user_id", cmd.UserID().String(), "err", err)
	}

	return Result{
		UserID: cmd.UserID().String(),
		Events: event.EventsFromDomain(events),
	}, nil
}

func (h *Handler) apply(ctx context.Context, cmd Command, verifiedHash, newHash password.PasswordHash) ([]domainevent.DomainEvent, error) {
	for try := 0; try < maxWriteTries; try++ {
		credential, err := h.credentials.ByUserID(ctx, cmd.UserID())
		if err != nil {
			return nil, fmt.Errorf("read the password credential to change it: %w", err)
		}
		if !credential.Hash().Equal(verifiedHash) {
			return nil, ErrCurrentPasswordWrong
		}
		if err := credential.Change(newHash, cmd.OccurredAt()); err != nil {
			return nil, fmt.Errorf("change password: %w", err)
		}
		events := credential.Events()
		credential.ClearEvents()
		err = h.credentials.Save(ctx, credential)
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("save password credential: %w", err)
		}
		return events, nil
	}
	return nil, ErrCurrentPasswordWrong
}
