package tenant_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func newMember(t *testing.T, of tenant.Tenant) user.User {
	t.Helper()
	email, err := uservo.NewEmail("alice@example.com")
	require.NoError(t, err)
	member, err := user.NewUser(of.ID(), email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleViewer, orgTestTime)
	require.NoError(t, err)
	return member
}

func newTenantNamed(t *testing.T, slug string) tenant.Tenant {
	t.Helper()
	created, err := tenant.NewTenant(mustTenantSlug(t, slug), organizationtest.TenantDisplayName(t, "Acme"), orgTestTime)
	require.NoError(t, err)
	return created
}

func TestAdmitsAnActiveMemberOfAnActiveTenant(t *testing.T) {
	acme := newTenantNamed(t, "acme")

	assert.True(t, acme.Admits(newMember(t, acme)))
}

func TestDoesNotAdmitAnyoneWhileTheTenantIsSuspended(t *testing.T) {
	acme := newTenantNamed(t, "acme")
	member := newMember(t, acme)
	require.NoError(t, acme.Suspend(orgTestTime.Add(1)))

	assert.False(t, acme.Admits(member))
}

func TestDoesNotAdmitADeactivatedMember(t *testing.T) {
	acme := newTenantNamed(t, "acme")
	member := newMember(t, acme)
	require.NoError(t, member.Deactivate(organizationtest.OtherAdministrators(t, 1), orgTestTime.Add(1)))

	assert.False(t, acme.Admits(member))
}

func TestDoesNotAdmitAMemberOfAnotherTenant(t *testing.T) {
	acme := newTenantNamed(t, "acme")
	other := newTenantNamed(t, "other")

	assert.False(t, acme.Admits(newMember(t, other)))
}
