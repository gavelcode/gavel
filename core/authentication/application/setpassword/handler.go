package setpassword

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	members     members.Members
	credentials repositories.PasswordCredentialRepository
	sessions    repositories.SessionRepository
	hasher      services.PasswordHasher
}

func NewHandler(
	organization members.Members, credentials repositories.PasswordCredentialRepository,
	sessions repositories.SessionRepository, hasher services.PasswordHasher,
) *Handler {
	if organization == nil {
		panic("authentication/setpassword: members must not be nil")
	}
	if credentials == nil {
		panic("authentication/setpassword: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/setpassword: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/setpassword: password hasher must not be nil")
	}
	return &Handler{members: organization, credentials: credentials, sessions: sessions, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.TenantSlug())
	if err != nil {
		return Result{}, fmt.Errorf("tenant: %w", err)
	}
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, fmt.Errorf("email: %w", err)
	}
	member, err := h.members.BySlugAndEmail(ctx, slug, email)
	if err != nil {
		return Result{}, fmt.Errorf("find the member whose password is set: %w", err)
	}
	hash, err := h.hasher.Hash(ctx, cmd.Temporary())
	if err != nil {
		return Result{}, fmt.Errorf("hash temporary password: %w", err)
	}

	credential, err := h.credentials.ByUserID(ctx, member.UserID)
	if errors.Is(err, passwordcredential.ErrNotFound) {
		credential, err = passwordcredential.NewPasswordCredential(member.UserID, hash, true, cmd.OccurredAt())
		if err != nil {
			return Result{}, fmt.Errorf("new password credential: %w", err)
		}
	} else if err != nil {
		return Result{}, fmt.Errorf("find password credential: %w", err)
	} else if err := credential.ReplaceWithTemporary(hash, cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("replace password: %w", err)
	}

	events := credential.Events()
	credential.ClearEvents()
	if err := h.credentials.Save(ctx, credential); err != nil {
		return Result{}, fmt.Errorf("save password credential: %w", err)
	}
	if err := h.sessions.DeleteAllForUser(ctx, member.UserID); err != nil {
		return Result{}, fmt.Errorf("delete sessions: %w", err)
	}
	return Result{UserID: member.UserID.String(), Events: event.EventsFromDomain(events)}, nil
}
