package createuser

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	members     members.Members
	credentials repositories.PasswordCredentialRepository
	hasher      services.PasswordHasher
}

func NewHandler(organization members.Members, credentials repositories.PasswordCredentialRepository, hasher services.PasswordHasher) *Handler {
	if organization == nil {
		panic("authentication/createuser: members must not be nil")
	}
	if credentials == nil {
		panic("authentication/createuser: password credentials repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/createuser: password hasher must not be nil")
	}
	return &Handler{members: organization, credentials: credentials, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, fmt.Errorf("email: %w", err)
	}
	role, err := uservo.NewRole(cmd.Role())
	if err != nil {
		return Result{}, fmt.Errorf("role: %w", err)
	}
	displayName, err := uservo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new user: %w", err)
	}

	member, err := h.members.Add(ctx, members.NewMember{
		TenantID: cmd.TenantID(), Email: email, DisplayName: displayName, Role: role, OccurredAt: cmd.OccurredAt(),
	})
	if errors.Is(err, members.ErrEmailTaken) {
		member, err = h.finishUnfinishedMember(ctx, cmd, email, role, displayName, err)
	}
	if err != nil {
		return Result{}, err
	}

	hash, err := h.hasher.Hash(ctx, cmd.Password())
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}
	credential, err := passwordcredential.NewPasswordCredential(member.UserID, hash, cmd.MustChangePassword(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new password credential: %w", err)
	}
	if err := h.credentials.Save(ctx, credential); err != nil {
		return Result{}, fmt.Errorf("save password credential: %w", err)
	}

	return Result{
		UserID:      member.UserID.String(),
		TenantID:    member.TenantID.String(),
		Email:       member.Email.String(),
		DisplayName: member.DisplayName,
		Role:        member.Role.String(),
		Events:      event.EventsFromDomain(credential.Events()),
	}, nil
}

func (h *Handler) finishUnfinishedMember(
	ctx context.Context, cmd Command, email uservo.Email, role uservo.Role, displayName uservo.DisplayName, taken error,
) (members.Member, error) {
	existing, err := h.members.ByTenantAndEmail(ctx, cmd.TenantID(), email)
	if err != nil {
		return members.Member{}, fmt.Errorf("find the member of a repeated request: %w", err)
	}
	if _, err := h.credentials.ByUserID(ctx, existing.UserID); err == nil {
		return members.Member{}, taken
	} else if !errors.Is(err, passwordcredential.ErrNotFound) {
		return members.Member{}, fmt.Errorf("find the credential of a repeated request: %w", err)
	}
	if existing.Role != role || existing.DisplayName != displayName.String() {
		return members.Member{}, &memberWithoutPasswordError{role: existing.Role.String(), name: existing.DisplayName}
	}
	return existing, nil
}
