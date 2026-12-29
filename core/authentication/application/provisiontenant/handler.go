package provisiontenant

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	members members.Members
	finder  *unfinishedmember.Finder
	giver   *temporarypassword.Giver
}

func NewHandler(organization members.Members, finder *unfinishedmember.Finder, giver *temporarypassword.Giver) *Handler {
	if organization == nil {
		panic("authentication/provisiontenant: members must not be nil")
	}
	if finder == nil {
		panic("authentication/provisiontenant: the finder of unfinished members must not be nil")
	}
	if giver == nil {
		panic("authentication/provisiontenant: the giver of passwords must not be nil")
	}
	return &Handler{members: organization, finder: finder, giver: giver}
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
	admin := organization.Admin
	if errors.Is(err, members.ErrSlugTaken) {
		taken := err
		admin, err = h.finder.InSlug(ctx, slug, unfinishedmember.Asked{Email: email, Role: uservo.RoleAdmin, DisplayName: adminName})
		if errors.Is(err, unfinishedmember.ErrNotUnfinished) || errors.Is(err, members.ErrMemberNotFound) {
			err = taken
		}
		if err == nil && !admin.OrganizationName.Equal(displayName) {
			err = &organizationNamedError{name: admin.OrganizationName.String()}
		}
	}
	if err != nil {
		return Result{}, err
	}
	return h.giveThePassword(ctx, cmd, organization, admin)
}

func (h *Handler) giveThePassword(ctx context.Context, cmd Command, organization members.Organization, admin members.Member) (Result, error) {
	given, err := h.giver.Give(ctx, admin, cmd.AdminPassword(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("give the password to the administrator: %w", err)
	}
	return Result{
		TenantID:    admin.TenantID.String(),
		AdminUserID: admin.UserID.String(),
		Events:      append(organization.Events, given.Events...),
	}, nil
}
