package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/memberview"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

type lookupWorld struct {
	lookup  *memorg.MemberLookup
	tenant  tenantagg.Tenant
	pending useragg.User
	admin   useragg.User
}

func newLookupWorld(t *testing.T) lookupWorld {
	t.Helper()
	ctx := context.Background()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	acme := newTenantForTest(t, "acme")
	require.NoError(t, tenants.Save(ctx, acme))
	admin := newUserForTest(t, acme.ID(), "admin@acme.com")
	require.NoError(t, users.Save(ctx, admin))
	pendingEmail, err := uservo.NewEmail("new@acme.com")
	require.NoError(t, err)
	pending, err := useragg.NewPendingUser(acme.ID(), pendingEmail, organizationtest.UserDisplayName(t, "Bob"), uservo.RoleViewer, testTime.Add(time.Hour))
	require.NoError(t, err)
	require.NoError(t, users.Save(ctx, pending))
	return lookupWorld{lookup: memorg.NewMemberLookup(tenants, users), tenant: acme, admin: admin, pending: pending}
}

func TestMemberLookupAnswersWhatTheRulesOfTheOrganizationSayOfAnActiveMember(t *testing.T) {
	world := newLookupWorld(t)

	byID, err := world.lookup.ByID(context.Background(), world.admin.ID())
	require.NoError(t, err)
	byEmail, err := world.lookup.ByTenantAndEmail(context.Background(), world.tenant.ID(), world.admin.Email())
	require.NoError(t, err)
	bySlug, err := world.lookup.BySlugAndEmail(context.Background(), world.tenant.Slug(), world.admin.Email())
	require.NoError(t, err)

	assert.Equal(t, byID, byEmail)
	assert.Equal(t, byID, bySlug)
	assert.Equal(t, memberview.Member{
		UserID: world.admin.ID().String(), TenantID: world.tenant.ID().String(), Email: "admin@acme.com", DisplayName: "Alice", Role: "admin",
		Admitted: true, PersonActive: true, OrganizationActive: true, OrganizationName: "Display acme", Pending: false, ActiveSince: testTime,
	}, byID)
}

func TestMemberLookupDoesNotAdmitAPendingMemberAndSaysSince(t *testing.T) {
	world := newLookupWorld(t)

	found, err := world.lookup.ByID(context.Background(), world.pending.ID())

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.True(t, found.Pending)
	assert.False(t, found.PersonActive)
	assert.Equal(t, testTime.Add(time.Hour), found.ActiveSince)
}

func TestMemberLookupDoesNotAdmitAnyoneOfASuspendedOrganization(t *testing.T) {
	ctx := context.Background()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	acme := newTenantForTest(t, "acme")
	member := newUserForTest(t, acme.ID(), "admin@acme.com")
	require.NoError(t, acme.Suspend(testTime.Add(time.Minute)))
	require.NoError(t, tenants.Save(ctx, acme))
	require.NoError(t, users.Save(ctx, member))

	found, err := memorg.NewMemberLookup(tenants, users).ByID(ctx, member.ID())

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.False(t, found.OrganizationActive)
	assert.True(t, found.PersonActive)
}

func TestMemberLookupSaysWhichPartIsMissing(t *testing.T) {
	world := newLookupWorld(t)
	ctx := context.Background()
	unknown := tenantvo.NewTenantID(uuid.New())
	stranger, err := uservo.NewEmail("nobody@acme.com")
	require.NoError(t, err)
	otherSlug, err := tenantvo.NewSlug("other")
	require.NoError(t, err)

	_, err = world.lookup.ByID(ctx, uservo.NewUserID(uuid.New()))
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
	_, err = world.lookup.ByTenantAndEmail(ctx, unknown, world.admin.Email())
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
	_, err = world.lookup.BySlugAndEmail(ctx, world.tenant.Slug(), stranger)
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
	_, err = world.lookup.BySlugAndEmail(ctx, otherSlug, world.admin.Email())
	require.ErrorIs(t, err, memberview.ErrTenantNotFound)
}

func TestMemberLookupCountsThePeopleOfTheOrganization(t *testing.T) {
	world := newLookupWorld(t)
	otherSlug, err := tenantvo.NewSlug("other")
	require.NoError(t, err)

	census, err := world.lookup.Population(context.Background(), world.tenant.Slug())
	require.NoError(t, err)
	_, missing := world.lookup.Population(context.Background(), otherSlug)

	assert.Equal(t, world.tenant.ID().String(), census.TenantID)
	assert.Equal(t, 2, census.Members)
	require.ErrorIs(t, missing, memberview.ErrTenantNotFound)
}
