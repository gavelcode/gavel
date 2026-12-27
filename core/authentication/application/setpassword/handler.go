package setpassword

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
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
		panic("authentication/setpassword: members must not be nil")
	}
	return &Handler{members: organization, giver: temporarypassword.NewGiver(organization, credentials, sessions, hasher)}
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
	events, err := h.giver.Give(ctx, member, cmd.Temporary(), true, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("give the temporary password: %w", err)
	}
	return Result{UserID: member.UserID.String(), TenantID: member.TenantID.String(), Events: events}, nil
}
