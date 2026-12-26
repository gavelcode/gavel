package provisiontenant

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
	hasher      services.PasswordHasher
}

func NewHandler(organization members.Members, credentials repositories.PasswordCredentialRepository, hasher services.PasswordHasher) *Handler {
	if organization == nil {
		panic("authentication/provisiontenant: members must not be nil")
	}
	if credentials == nil {
		panic("authentication/provisiontenant: password credentials repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/provisiontenant: password hasher must not be nil")
	}
	return &Handler{members: organization, credentials: credentials, hasher: hasher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.Slug())
	if err != nil {
		return Result{}, fmt.Errorf("tenant slug: %w", err)
	}
	email, err := uservo.NewEmail(cmd.AdminEmail())
	if err != nil {
		return Result{}, fmt.Errorf("admin email: %w", err)
	}
	displayName, err := tenantvo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new tenant: %w", err)
	}
	adminName, err := uservo.NewDisplayName(cmd.AdminDisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new admin user: %w", err)
	}

	organization, err := h.members.Provision(ctx, members.NewOrganization{
		Slug: slug, DisplayName: displayName, AdminEmail: email, AdminDisplayName: adminName, OccurredAt: cmd.OccurredAt(),
	})
	var admin members.Member
	if errors.Is(err, members.ErrSlugTaken) {
		admin, err = h.finishUnfinishedAdmin(ctx, slug, email, err)
	} else if err == nil {
		admin = organization.Admin
	}
	if err != nil {
		return Result{}, err
	}

	hash, err := h.hasher.Hash(ctx, cmd.AdminPassword())
	if err != nil {
		return Result{}, fmt.Errorf("hash admin password: %w", err)
	}
	credential, err := passwordcredential.NewPasswordCredential(admin.UserID, hash, true, cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("new admin password credential: %w", err)
	}
	if err := h.credentials.Save(ctx, credential); err != nil {
		return Result{}, fmt.Errorf("save admin password credential: %w", err)
	}

	return Result{
		TenantID:    admin.TenantID.String(),
		AdminUserID: admin.UserID.String(),
		Events:      event.EventsFromDomain(credential.Events()),
	}, nil
}

func (h *Handler) finishUnfinishedAdmin(ctx context.Context, slug tenantvo.Slug, email uservo.Email, taken error) (members.Member, error) {
	existing, err := h.members.BySlugAndEmail(ctx, slug, email)
	if errors.Is(err, members.ErrMemberNotFound) {
		return members.Member{}, taken
	}
	if err != nil {
		return members.Member{}, fmt.Errorf("find the administrator of a repeated request: %w", err)
	}
	if existing.Role != uservo.RoleAdmin {
		return members.Member{}, taken
	}
	if _, err := h.credentials.ByUserID(ctx, existing.UserID); err == nil {
		return members.Member{}, taken
	} else if !errors.Is(err, passwordcredential.ErrNotFound) {
		return members.Member{}, fmt.Errorf("find the credential of a repeated request: %w", err)
	}
	return existing, nil
}
