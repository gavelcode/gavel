package organizationmembers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var _ members.Members = (*Members)(nil)

type Members struct {
	add     *adduser.Handler
	byEmail *memberbyemail.Handler
	byID    *memberbyid.Handler
	bySlug  *memberbyslug.Handler
	provide *provision.Handler
}

func New(add *adduser.Handler, byEmail *memberbyemail.Handler, byID *memberbyid.Handler, bySlug *memberbyslug.Handler, provide *provision.Handler) *Members {
	if add == nil {
		panic("organizationmembers: adduser handler must not be nil")
	}
	if byEmail == nil {
		panic("organizationmembers: memberbyemail handler must not be nil")
	}
	if byID == nil {
		panic("organizationmembers: memberbyid handler must not be nil")
	}
	if bySlug == nil {
		panic("organizationmembers: memberbyslug handler must not be nil")
	}
	if provide == nil {
		panic("organizationmembers: provision handler must not be nil")
	}
	return &Members{add: add, byEmail: byEmail, byID: byID, bySlug: bySlug, provide: provide}
}

func (m *Members) Add(ctx context.Context, member members.NewMember) (members.Member, error) {
	cmd, err := adduser.NewCommand(
		member.TenantID.String(), member.Email.String(), member.DisplayName.String(), member.Role.String(), member.OccurredAt)
	if err != nil {
		return members.Member{}, fmt.Errorf("add member command: %w", err)
	}
	result, err := m.add.Execute(ctx, cmd)
	if err != nil {
		return members.Member{}, translate(fmt.Errorf("add member: %w", err))
	}
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, true, member.OccurredAt)
}

func (m *Members) ByTenantAndEmail(ctx context.Context, tenantID tenantvo.TenantID, email uservo.Email) (members.Member, error) {
	query, err := memberbyemail.NewQuery(tenantID.String(), email.String())
	if err != nil {
		return members.Member{}, fmt.Errorf("member by email query: %w", err)
	}
	result, err := m.byEmail.Execute(ctx, query)
	if err != nil {
		return members.Member{}, translate(fmt.Errorf("find member by email: %w", err))
	}
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.ActiveSince)
}

func (m *Members) ByID(ctx context.Context, userID uservo.UserID) (members.Member, error) {
	query, err := memberbyid.NewQuery(userID.String())
	if err != nil {
		return members.Member{}, fmt.Errorf("member by id query: %w", err)
	}
	result, err := m.byID.Execute(ctx, query)
	if err != nil {
		return members.Member{}, translate(fmt.Errorf("find member by id: %w", err))
	}
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.ActiveSince)
}

func (m *Members) BySlugAndEmail(ctx context.Context, slug tenantvo.Slug, email uservo.Email) (members.Member, error) {
	query, err := memberbyslug.NewQuery(slug.String(), email.String())
	if err != nil {
		return members.Member{}, fmt.Errorf("member by slug query: %w", err)
	}
	result, err := m.bySlug.Execute(ctx, query)
	if err != nil {
		return members.Member{}, translate(fmt.Errorf("find member by slug: %w", err))
	}
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.ActiveSince)
}

func (m *Members) Provision(ctx context.Context, organization members.NewOrganization) (members.Organization, error) {
	cmd, err := provision.NewCommand(
		organization.Slug.String(), organization.DisplayName.String(), organization.AdminEmail.String(),
		organization.AdminDisplayName.String(), organization.OccurredAt)
	if err != nil {
		return members.Organization{}, fmt.Errorf("provision command: %w", err)
	}
	result, err := m.provide.Execute(ctx, cmd)
	if err != nil {
		return members.Organization{}, translate(fmt.Errorf("provision organization: %w", err))
	}
	tenantID, err := tenantvo.ParseTenantID(result.TenantID)
	if err != nil {
		return members.Organization{}, fmt.Errorf("provisioned tenant id: %w", err)
	}
	admin, err := memberOf(result.AdminUserID, result.TenantID, organization.AdminEmail.String(),
		organization.AdminDisplayName.String(), uservo.RoleAdmin.String(), true, organization.OccurredAt)
	if err != nil {
		return members.Organization{}, err
	}
	return members.Organization{TenantID: tenantID, Admin: admin}, nil
}

func memberOf(userID, tenantID, email, displayName, role string, admitted bool, activeSince time.Time) (members.Member, error) {
	parsedUser, err := uservo.ParseUserID(userID)
	if err != nil {
		return members.Member{}, fmt.Errorf("member id %q: %w", userID, err)
	}
	parsedTenant, err := tenantvo.ParseTenantID(tenantID)
	if err != nil {
		return members.Member{}, fmt.Errorf("member tenant id %q: %w", tenantID, err)
	}
	parsedEmail, err := uservo.NewEmail(email)
	if err != nil {
		return members.Member{}, fmt.Errorf("member email: %w", err)
	}
	parsedRole, err := uservo.NewRole(role)
	if err != nil {
		return members.Member{}, fmt.Errorf("member role: %w", err)
	}
	return members.Member{UserID: parsedUser, TenantID: parsedTenant, Email: parsedEmail, DisplayName: displayName, Role: parsedRole, Admitted: admitted, ActiveSince: activeSince}, nil
}

func translate(err error) error {
	switch {
	case errors.Is(err, adduser.ErrEmailAlreadyInUse):
		return fmt.Errorf("%w: %w", members.ErrEmailTaken, err)
	case errors.Is(err, memberbyid.ErrUserNotFound):
		return fmt.Errorf("%w: %w", members.ErrMemberNotFound, err)
	case errors.Is(err, provision.ErrSlugTaken):
		return fmt.Errorf("%w: %w", members.ErrSlugTaken, err)
	case errors.Is(err, memberbyid.ErrTenantNotFound):
		return fmt.Errorf("%w: %w", members.ErrTenantNotFound, err)
	default:
		return err
	}
}
