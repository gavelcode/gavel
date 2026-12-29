package authenticationtest_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var fakeTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func provisioned(t *testing.T) (*authenticationtest.FakeMembers, members.Organization) {
	t.Helper()
	fake := authenticationtest.NewFakeMembers()
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	name, err := tenantvo.NewDisplayName("Acme")
	require.NoError(t, err)
	email, err := uservo.NewEmail("admin@acme.com")
	require.NoError(t, err)
	adminName, err := uservo.NewDisplayName("Administrator")
	require.NoError(t, err)
	created, err := fake.Provision(context.Background(), members.NewOrganization{
		Slug: slug, DisplayName: name, AdminEmail: email, AdminDisplayName: adminName, OccurredAt: fakeTime,
	})
	require.NoError(t, err)
	return fake, created
}

func TestTheFakeProvisionsAnOrganizationWhoseAdministratorWaitsForAPassword(t *testing.T) {
	fake, created := provisioned(t)

	found, err := fake.ByID(context.Background(), created.Admin.UserID)

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.True(t, found.Pending)
	assert.True(t, found.OrganizationActive)
	assert.Equal(t, uservo.RoleAdmin, found.Role)
	assert.Equal(t, "Acme", found.OrganizationName.String())
}

func TestTheFakeAdmitsWhoGotAPassword(t *testing.T) {
	fake, created := provisioned(t)

	_, err := fake.Admit(context.Background(), created.Admin, fakeTime.Add(time.Hour))
	require.NoError(t, err)

	found, err := fake.ByTenantAndEmail(context.Background(), created.TenantID, created.Admin.Email)
	require.NoError(t, err)
	assert.True(t, found.Admitted)
	assert.False(t, found.Pending)
	assert.Equal(t, fakeTime.Add(time.Hour), found.ActiveSince)
}

func TestTheFakeRefusesAnOrganizationTakenAndAnEmailTaken(t *testing.T) {
	fake, created := provisioned(t)
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	name, err := tenantvo.NewDisplayName("Again")
	require.NoError(t, err)
	adminName, err := uservo.NewDisplayName("Someone")
	require.NoError(t, err)

	_, err = fake.Provision(context.Background(), members.NewOrganization{
		Slug: slug, DisplayName: name, AdminEmail: created.Admin.Email, AdminDisplayName: adminName, OccurredAt: fakeTime,
	})
	require.ErrorIs(t, err, members.ErrSlugTaken)

	_, err = fake.Add(context.Background(), members.NewMember{
		TenantID: created.TenantID, Email: created.Admin.Email, DisplayName: adminName, Role: uservo.RoleViewer, OccurredAt: fakeTime,
	})
	require.ErrorIs(t, err, members.ErrEmailTaken)
}

func TestTheFakeSaysWhichPartIsMissing(t *testing.T) {
	fake, created := provisioned(t)
	other, err := tenantvo.NewSlug("other")
	require.NoError(t, err)

	_, err = fake.BySlugAndEmail(context.Background(), other, created.Admin.Email)
	require.ErrorIs(t, err, members.ErrTenantNotFound)
	stranger, err := uservo.NewEmail("nobody@acme.com")
	require.NoError(t, err)
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	_, err = fake.BySlugAndEmail(context.Background(), slug, stranger)
	require.ErrorIs(t, err, members.ErrMemberNotFound)
}

func TestTheFakeNoLongerAdmitsAnyoneOfASuspendedOrganizationNorADeactivatedMember(t *testing.T) {
	fake, created := provisioned(t)
	_, err := fake.Admit(context.Background(), created.Admin, fakeTime)
	require.NoError(t, err)

	fake.Deactivate(t, created.Admin.UserID, fakeTime.Add(time.Minute))
	deactivated, err := fake.ByID(context.Background(), created.Admin.UserID)
	require.NoError(t, err)
	assert.False(t, deactivated.Admitted)
	assert.False(t, deactivated.PersonActive)

	fake.Reactivate(t, created.Admin.UserID, fakeTime.Add(2*time.Minute))
	fake.Suspend(t, created.TenantID, fakeTime.Add(3*time.Minute))
	suspended, err := fake.ByID(context.Background(), created.Admin.UserID)
	require.NoError(t, err)
	assert.False(t, suspended.Admitted)
	assert.False(t, suspended.OrganizationActive)
	assert.True(t, suspended.PersonActive)

	fake.Resume(t, created.TenantID, fakeTime.Add(time.Hour))
	back, err := fake.ByID(context.Background(), created.Admin.UserID)
	require.NoError(t, err)
	assert.True(t, back.Admitted)
	assert.Equal(t, fakeTime.Add(time.Hour), back.ActiveSince)
}

func TestTheFakeCountsThePeopleOfAnOrganization(t *testing.T) {
	fake, created := provisioned(t)
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)

	census, err := fake.Population(context.Background(), slug)

	require.NoError(t, err)
	assert.Equal(t, created.TenantID, census.TenantID)
	assert.Equal(t, 1, census.Members)
}

func TestTheFakeKeepsAnOrganizationThatNobodyBelongsTo(t *testing.T) {
	fake := authenticationtest.NewFakeMembers()
	slug, err := tenantvo.NewSlug("empty")
	require.NoError(t, err)
	name, err := tenantvo.NewDisplayName("Empty")
	require.NoError(t, err)

	id := fake.Organization(t, slug, name, fakeTime)

	census, err := fake.Population(context.Background(), slug)
	require.NoError(t, err)
	assert.Equal(t, id, census.TenantID)
	assert.Zero(t, census.Members)
}

func TestTheFakeChangesTheRoleOfAMember(t *testing.T) {
	fake, created := provisioned(t)

	fake.ChangeRole(t, created.Admin.UserID, uservo.RoleViewer)

	changed, err := fake.ByID(context.Background(), created.Admin.UserID)
	require.NoError(t, err)
	assert.Equal(t, uservo.RoleViewer, changed.Role)
}
