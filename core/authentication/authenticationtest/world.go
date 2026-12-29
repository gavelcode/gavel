package authenticationtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const MemberPassword = "hunter22"

type Organization struct {
	id          tenantvo.TenantID
	slug        tenantvo.Slug
	displayName string
}

func (o Organization) ID() tenantvo.TenantID { return o.id }
func (o Organization) Slug() tenantvo.Slug   { return o.slug }
func (o Organization) DisplayName() string   { return o.displayName }

type Person struct {
	member members.Member
}

func (p Person) ID() uservo.UserID           { return p.member.UserID }
func (p Person) TenantID() tenantvo.TenantID { return p.member.TenantID }
func (p Person) Email() uservo.Email         { return p.member.Email }
func (p Person) DisplayName() string         { return p.member.DisplayName.String() }
func (p Person) Role() uservo.Role           { return p.member.Role }
func (p Person) ActiveSince() time.Time      { return p.member.ActiveSince }
func (p Person) Member() members.Member      { return p.member }

type World struct {
	Fake        *FakeMembers
	Credentials *memauth.PasswordCredentialRepository
	Hasher      *memauth.FakeHasher
	Members     members.Members
	Tenant      Organization
	At          time.Time
}

func NewWorld(tb testing.TB, now time.Time) World {
	tb.Helper()
	fake := NewFakeMembers()
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(tb, err)
	name, err := tenantvo.NewDisplayName("Acme")
	require.NoError(tb, err)
	adminEmail, err := uservo.NewEmail("founder@acme.invalid")
	require.NoError(tb, err)
	adminName, err := uservo.NewDisplayName("Founder")
	require.NoError(tb, err)
	created, err := fake.Provision(tb.Context(), members.NewOrganization{
		Slug: slug, DisplayName: name, AdminEmail: adminEmail, AdminDisplayName: adminName, OccurredAt: now,
	})
	require.NoError(tb, err)
	return World{
		Fake: fake, Credentials: memauth.NewPasswordCredentialRepository(), Hasher: memauth.NewFakeHasher(), Members: fake,
		Tenant: Organization{id: created.TenantID, slug: slug, displayName: name.String()}, At: now,
	}
}

func (w World) Member(tb testing.TB, email string, role uservo.Role, mustChange bool) Person {
	tb.Helper()
	address, err := uservo.NewEmail(email)
	require.NoError(tb, err)
	name, err := uservo.NewDisplayName("Alice")
	require.NoError(tb, err)
	added, err := w.Fake.Add(tb.Context(), members.NewMember{
		TenantID: w.Tenant.ID(), Email: address, DisplayName: name, Role: role, OccurredAt: w.At,
	})
	require.NoError(tb, err)
	_, err = w.Fake.Admit(tb.Context(), added.Member, w.At)
	require.NoError(tb, err)
	stored, err := w.Fake.ByID(tb.Context(), added.Member.UserID)
	require.NoError(tb, err)
	Credential(tb, w.Credentials, w.Hasher, stored.UserID, MemberPassword, mustChange, w.At)
	return Person{member: stored}
}

func (w World) Suspend(tb testing.TB) {
	tb.Helper()
	w.Fake.Suspend(tb, w.Tenant.ID(), w.At.Add(time.Minute))
}

func (w World) Deactivate(tb testing.TB, member Person) {
	tb.Helper()
	w.Fake.Deactivate(tb, member.ID(), w.At.Add(time.Minute))
}
