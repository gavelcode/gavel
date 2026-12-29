package memory

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/memberview"
	"github.com/usegavel/gavel/core/organization/application/population"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/admittance"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var (
	_ memberbyemail.Finder = (*MemberLookup)(nil)
	_ memberbyid.Finder    = (*MemberLookup)(nil)
	_ memberbyslug.Finder  = (*MemberLookup)(nil)
	_ population.Finder    = (*MemberLookup)(nil)
)

type MemberLookup struct {
	tenants *TenantRepository
	users   *UserRepository
}

func NewMemberLookup(tenants *TenantRepository, users *UserRepository) *MemberLookup {
	return &MemberLookup{tenants: tenants, users: users}
}

func (l *MemberLookup) ByID(_ context.Context, userID uservo.UserID) (memberview.Member, error) {
	l.tenants.mu.RLock()
	defer l.tenants.mu.RUnlock()
	l.users.mu.RLock()
	defer l.users.mu.RUnlock()
	member, found := l.users.byID[userID.String()]
	if !found {
		return memberview.Member{}, fmt.Errorf("%w: %s", memberview.ErrUserNotFound, userID)
	}
	return l.viewOf(member)
}

func (l *MemberLookup) ByTenantAndEmail(_ context.Context, tenantID tenantvo.TenantID, email uservo.Email) (memberview.Member, error) {
	l.tenants.mu.RLock()
	defer l.tenants.mu.RUnlock()
	l.users.mu.RLock()
	defer l.users.mu.RUnlock()
	id, found := l.users.idByTenantEmail[tenantEmailKey(tenantID, email)]
	if !found {
		return memberview.Member{}, fmt.Errorf("%w: %s/%s", memberview.ErrUserNotFound, tenantID, email)
	}
	return l.viewOf(l.users.byID[id])
}

func (l *MemberLookup) BySlugAndEmail(_ context.Context, slug tenantvo.Slug, email uservo.Email) (memberview.Member, error) {
	l.tenants.mu.RLock()
	defer l.tenants.mu.RUnlock()
	l.users.mu.RLock()
	defer l.users.mu.RUnlock()
	home, found := l.tenantBySlug(slug)
	if !found {
		return memberview.Member{}, fmt.Errorf("%w: %s", memberview.ErrTenantNotFound, slug)
	}
	id, found := l.users.idByTenantEmail[tenantEmailKey(home.ID(), email)]
	if !found {
		return memberview.Member{}, fmt.Errorf("%w: %s/%s", memberview.ErrUserNotFound, slug, email)
	}
	return l.viewOf(l.users.byID[id])
}

func (l *MemberLookup) Population(_ context.Context, slug tenantvo.Slug) (population.Result, error) {
	l.tenants.mu.RLock()
	defer l.tenants.mu.RUnlock()
	l.users.mu.RLock()
	defer l.users.mu.RUnlock()
	home, found := l.tenantBySlug(slug)
	if !found {
		return population.Result{}, fmt.Errorf("%w: %s", memberview.ErrTenantNotFound, slug)
	}
	members := 0
	for _, member := range l.users.byID {
		if member.TenantID().Equal(home.ID()) {
			members++
		}
	}
	return population.Result{TenantID: home.ID().String(), Members: members}, nil
}

func (l *MemberLookup) tenantBySlug(slug tenantvo.Slug) (tenantagg.Tenant, bool) {
	id, found := l.tenants.bySlug[slug.String()]
	if !found {
		return tenantagg.Tenant{}, false
	}
	home, found := l.tenants.byID[id]
	return home, found
}

func (l *MemberLookup) viewOf(member useragg.User) (memberview.Member, error) {
	home, found := l.tenants.byID[member.TenantID().String()]
	if !found {
		return memberview.Member{}, fmt.Errorf("%w: %s", memberview.ErrTenantNotFound, member.TenantID())
	}
	return viewOf(home, member), nil
}

func viewOf(home tenantagg.Tenant, member useragg.User) memberview.Member {
	admitted := admittance.New(home.ID(), home.Status(), home.ActiveSince(), member.TenantID(), member.IsActive(), member.ActiveSince())
	return memberview.Member{
		UserID:             member.ID().String(),
		TenantID:           member.TenantID().String(),
		Email:              member.Email().String(),
		DisplayName:        member.DisplayName(),
		Role:               member.Role().String(),
		Admitted:           admitted.Admits(),
		PersonActive:       member.IsActive(),
		OrganizationActive: home.Status().IsActive(),
		OrganizationName:   home.DisplayName(),
		Pending:            member.IsPending(),
		ActiveSince:        admitted.Since(),
	}
}
