package organizationmembers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/admituser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/memberview"
	"github.com/usegavel/gavel/core/organization/application/population"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ members.Members = (*Members)(nil)

type Members struct {
	add     *adduser.Handler
	byEmail *memberbyemail.Handler
	byID    *memberbyid.Handler
	bySlug  *memberbyslug.Handler
	provide *provision.Handler
	admit   *admituser.Handler
	census  *population.Handler
}

func New(
	add *adduser.Handler, byEmail *memberbyemail.Handler, byID *memberbyid.Handler, bySlug *memberbyslug.Handler,
	provide *provision.Handler, admit *admituser.Handler, census *population.Handler,
) *Members {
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
	if admit == nil {
		panic("organizationmembers: admituser handler must not be nil")
	}
	if census == nil {
		panic("organizationmembers: population handler must not be nil")
	}
	return &Members{add: add, byEmail: byEmail, byID: byID, bySlug: bySlug, provide: provide, admit: admit, census: census}
}

func (m *Members) Add(ctx context.Context, member members.NewMember) (members.Addition, error) {
	cmd, err := adduser.NewCommand(
		member.TenantID.String(), member.Email.String(), member.DisplayName.String(), member.Role.String(), member.OccurredAt)
	if err != nil {
		return members.Addition{}, fmt.Errorf("add member command: %w", err)
	}
	result, err := m.add.Execute(ctx, cmd)
	if err != nil {
		return members.Addition{}, translate(fmt.Errorf("add member: %w", err))
	}
	added, err := memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.PersonActive, result.OrganizationActive, result.OrganizationName, result.Pending, result.ActiveSince)
	if err != nil {
		return members.Addition{}, err
	}
	return members.Addition{Member: added, Events: result.Events}, nil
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
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.PersonActive, result.OrganizationActive, result.OrganizationName, result.Pending, result.ActiveSince)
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
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.PersonActive, result.OrganizationActive, result.OrganizationName, result.Pending, result.ActiveSince)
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
	return memberOf(result.UserID, result.TenantID, result.Email, result.DisplayName, result.Role, result.Admitted, result.PersonActive, result.OrganizationActive, result.OrganizationName, result.Pending, result.ActiveSince)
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
		return members.Organization{}, database.Unreadable("organization "+result.TenantID, fmt.Errorf("id: %w", err))
	}
	admin, err := memberOf(result.AdminUserID, result.TenantID, organization.AdminEmail.String(),
		organization.AdminDisplayName.String(), result.AdminRole, result.AdminAdmitted, result.AdminPersonActive, result.AdminOrganizationActive, organization.DisplayName.String(), result.AdminPending, result.AdminActiveSince)
	if err != nil {
		return members.Organization{}, err
	}
	return members.Organization{TenantID: tenantID, Admin: admin, Events: result.Events}, nil
}

func (m *Members) Admit(ctx context.Context, member members.Member, at time.Time) ([]event.Event, error) {
	cmd, err := admituser.NewCommand(member.TenantID.String(), member.UserID.String(), at)
	if err != nil {
		return nil, fmt.Errorf("admit member command: %w", err)
	}
	result, err := m.admit.Execute(ctx, cmd)
	if err != nil {
		return nil, translate(fmt.Errorf("admit member: %w", err))
	}
	return result.Events, nil
}

func (m *Members) Population(ctx context.Context, slug tenantvo.Slug) (members.Population, error) {
	query, err := population.NewQuery(slug.String())
	if err != nil {
		return members.Population{}, fmt.Errorf("population query: %w", err)
	}
	result, err := m.census.Execute(ctx, query)
	if err != nil {
		return members.Population{}, translate(fmt.Errorf("count the people of the organization: %w", err))
	}
	tenantID, err := tenantvo.ParseTenantID(result.TenantID)
	if err != nil {
		return members.Population{}, database.Unreadable("organization "+result.TenantID, fmt.Errorf("id: %w", err))
	}
	return members.Population{TenantID: tenantID, Members: result.Members}, nil
}

func memberOf(userID, tenantID, email, displayName, role string, admitted, personActive, organizationActive bool, organizationName string, pending bool, activeSince time.Time) (members.Member, error) {
	parsedUser, err := uservo.ParseUserID(userID)
	if err != nil {
		return members.Member{}, database.Unreadable("user "+userID, fmt.Errorf("id: %w", err))
	}
	parsedTenant, err := tenantvo.ParseTenantID(tenantID)
	if err != nil {
		return members.Member{}, database.Unreadable("user "+userID, fmt.Errorf("organization id: %w", err))
	}
	parsedEmail, err := uservo.ReconstituteEmail(email)
	if err != nil {
		return members.Member{}, database.Unreadable("user "+userID, fmt.Errorf("email: %w", err))
	}
	parsedRole, err := uservo.NewRole(role)
	if err != nil {
		return members.Member{}, database.Unreadable("user "+userID, fmt.Errorf("role: %w", err))
	}
	parsedName, err := uservo.ReconstituteDisplayName(displayName)
	if err != nil {
		return members.Member{}, database.Unreadable("user "+userID, fmt.Errorf("display name: %w", err))
	}
	parsedOrganization, err := tenantvo.NewDisplayName(organizationName)
	if err != nil {
		return members.Member{}, database.Unreadable("organization "+tenantID, fmt.Errorf("display name: %w", err))
	}
	return members.Member{UserID: parsedUser, TenantID: parsedTenant, Email: parsedEmail, DisplayName: parsedName, Role: parsedRole, Admitted: admitted, PersonActive: personActive, OrganizationActive: organizationActive, OrganizationName: parsedOrganization, Pending: pending, ActiveSince: activeSince}, nil
}

func translate(err error) error {
	switch {
	case errors.Is(err, adduser.ErrEmailAlreadyInUse):
		return fmt.Errorf("%w: %w", members.ErrEmailTaken, err)
	case errors.Is(err, memberview.ErrUserNotFound), errors.Is(err, admituser.ErrUserNotFound):
		return fmt.Errorf("%w: %w", members.ErrMemberNotFound, err)
	case errors.Is(err, provision.ErrSlugTaken):
		return fmt.Errorf("%w: %w", members.ErrSlugTaken, err)
	case errors.Is(err, memberview.ErrTenantNotFound), errors.Is(err, adduser.ErrTenantNotFound):
		return fmt.Errorf("%w: %w", members.ErrTenantNotFound, err)
	default:
		return err
	}
}
