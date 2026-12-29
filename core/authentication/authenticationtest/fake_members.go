package authenticationtest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/admittance"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
)

var _ members.Members = (*FakeMembers)(nil)

type fakeOrganization struct {
	id          tenantvo.TenantID
	slug        tenantvo.Slug
	displayName tenantvo.DisplayName
	status      tenantvo.Status
	activeSince time.Time
}

type fakePerson struct {
	id          uservo.UserID
	tenantID    tenantvo.TenantID
	email       uservo.Email
	displayName uservo.DisplayName
	role        uservo.Role
	active      bool
	pending     bool
	activeSince time.Time
}

type FakeMembers struct {
	mu            sync.Mutex
	organizations map[string]*fakeOrganization
	people        map[string]*fakePerson
}

func NewFakeMembers() *FakeMembers {
	return &FakeMembers{organizations: map[string]*fakeOrganization{}, people: map[string]*fakePerson{}}
}

func (f *FakeMembers) Add(_ context.Context, member members.NewMember) (members.Addition, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	home, found := f.organizations[member.TenantID.String()]
	if !found {
		return members.Addition{}, fmt.Errorf("%w: %s", members.ErrTenantNotFound, member.TenantID)
	}
	if !home.status.IsActive() {
		return members.Addition{}, fmt.Errorf("%w: cannot create user under a suspended tenant", uservo.ErrInvalidUser)
	}
	added, err := f.addPerson(home, member.Email, member.DisplayName, member.Role, member.OccurredAt)
	if err != nil {
		return members.Addition{}, err
	}
	return members.Addition{Member: f.view(home, added)}, nil
}

func (f *FakeMembers) Provision(_ context.Context, organization members.NewOrganization) (members.Organization, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, existing := range f.organizations {
		if existing.slug.Equal(organization.Slug) {
			return members.Organization{}, fmt.Errorf("%w: %s", members.ErrSlugTaken, organization.Slug)
		}
	}
	home := &fakeOrganization{
		id: tenantvo.NewTenantID(newID()), slug: organization.Slug, displayName: organization.DisplayName,
		status: tenantvo.StatusActive, activeSince: organization.OccurredAt,
	}
	f.organizations[home.id.String()] = home
	admin, err := f.addPerson(home, organization.AdminEmail, organization.AdminDisplayName, uservo.RoleAdmin, organization.OccurredAt)
	if err != nil {
		return members.Organization{}, err
	}
	return members.Organization{TenantID: home.id, Admin: f.view(home, admin)}, nil
}

func (f *FakeMembers) ByTenantAndEmail(_ context.Context, tenantID tenantvo.TenantID, email uservo.Email) (members.Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	home, found := f.organizations[tenantID.String()]
	if !found {
		return members.Member{}, fmt.Errorf("%w: %s", members.ErrMemberNotFound, tenantID)
	}
	return f.byEmail(home, email)
}

func (f *FakeMembers) BySlugAndEmail(_ context.Context, slug tenantvo.Slug, email uservo.Email) (members.Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, home := range f.organizations {
		if home.slug.Equal(slug) {
			return f.byEmail(home, email)
		}
	}
	return members.Member{}, fmt.Errorf("%w: %s", members.ErrTenantNotFound, slug)
}

func (f *FakeMembers) ByID(_ context.Context, userID uservo.UserID) (members.Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	person, found := f.people[userID.String()]
	if !found {
		return members.Member{}, fmt.Errorf("%w: %s", members.ErrMemberNotFound, userID)
	}
	return f.view(f.organizations[person.tenantID.String()], person), nil
}

func (f *FakeMembers) Admit(_ context.Context, member members.Member, occurredAt time.Time) ([]event.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	person, found := f.people[member.UserID.String()]
	if !found {
		return nil, fmt.Errorf("%w: %s", members.ErrMemberNotFound, member.UserID)
	}
	if person.pending {
		person.pending, person.active, person.activeSince = false, true, occurredAt
	}
	return nil, nil
}

func (f *FakeMembers) Population(_ context.Context, slug tenantvo.Slug) (members.Population, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, home := range f.organizations {
		if !home.slug.Equal(slug) {
			continue
		}
		count := 0
		for _, person := range f.people {
			if person.tenantID.Equal(home.id) {
				count++
			}
		}
		return members.Population{TenantID: home.id, Members: count}, nil
	}
	return members.Population{}, fmt.Errorf("%w: %s", members.ErrTenantNotFound, slug)
}

func (f *FakeMembers) addPerson(home *fakeOrganization, email uservo.Email, displayName uservo.DisplayName, role uservo.Role, occurredAt time.Time) (*fakePerson, error) {
	for _, existing := range f.people {
		if existing.tenantID.Equal(home.id) && existing.email.Equal(email) {
			return nil, fmt.Errorf("%w: %s", members.ErrEmailTaken, email)
		}
	}
	person := &fakePerson{
		id: uservo.NewUserID(newID()), tenantID: home.id, email: email, displayName: displayName, role: role,
		pending: true, activeSince: occurredAt,
	}
	f.people[person.id.String()] = person
	return person, nil
}

func (f *FakeMembers) byEmail(home *fakeOrganization, email uservo.Email) (members.Member, error) {
	for _, person := range f.people {
		if person.tenantID.Equal(home.id) && person.email.Equal(email) {
			return f.view(home, person), nil
		}
	}
	return members.Member{}, fmt.Errorf("%w: %s", members.ErrMemberNotFound, email)
}

func (f *FakeMembers) view(home *fakeOrganization, person *fakePerson) members.Member {
	admitted := admittance.New(home.id, home.status, home.activeSince, person.tenantID, person.active, person.activeSince)
	return members.Member{
		UserID: person.id, TenantID: person.tenantID, Email: person.email, DisplayName: person.displayName, Role: person.role,
		Admitted: admitted.Admits(), PersonActive: person.active, OrganizationActive: home.status.IsActive(),
		OrganizationName: home.displayName, Pending: person.pending, ActiveSince: admitted.Since(),
	}
}

func (f *FakeMembers) Organization(tb testing.TB, slug tenantvo.Slug, displayName tenantvo.DisplayName, occurredAt time.Time) tenantvo.TenantID {
	tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	home := &fakeOrganization{
		id: tenantvo.NewTenantID(newID()), slug: slug, displayName: displayName,
		status: tenantvo.StatusActive, activeSince: occurredAt,
	}
	f.organizations[home.id.String()] = home
	return home.id
}

func (f *FakeMembers) Suspend(tb testing.TB, tenantID tenantvo.TenantID, _ time.Time) {
	tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	home, found := f.organizations[tenantID.String()]
	require.True(tb, found, "no such organization")
	home.status = tenantvo.StatusSuspended
}

func (f *FakeMembers) Resume(tb testing.TB, tenantID tenantvo.TenantID, occurredAt time.Time) {
	tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	home, found := f.organizations[tenantID.String()]
	require.True(tb, found, "no such organization")
	home.status, home.activeSince = tenantvo.StatusActive, occurredAt
}

func (f *FakeMembers) Deactivate(tb testing.TB, userID uservo.UserID, _ time.Time) {
	tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	person, found := f.people[userID.String()]
	require.True(tb, found, "no such member")
	person.active = false
}

func (f *FakeMembers) Reactivate(tb testing.TB, userID uservo.UserID, occurredAt time.Time) {
	tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	person, found := f.people[userID.String()]
	require.True(tb, found, "no such member")
	person.active, person.activeSince = true, occurredAt
}

func newID() uuid.UUID { return uuid.New() }
