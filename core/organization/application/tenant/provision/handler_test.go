package provision_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func newHandler() (*provision.Handler, *memorg.TenantRepository, *memorg.UserRepository) {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	provisioner := memorg.NewProvisioner(tenants, users)
	return provision.NewHandler(provisioner), tenants, users
}

func TestExecuteProvisionsTenantWithAdmin(t *testing.T) {
	handler, tenants, users := newHandler()

	cmd, err := provision.NewCommand("acme", "Acme Corp", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.NotEmpty(t, result.TenantID)
	assert.NotEmpty(t, result.AdminUserID)
	assert.Equal(t, "admin", result.AdminRole)
	assert.False(t, result.AdminAdmitted, "the administrator cannot enter until a password is given")
	assert.False(t, result.AdminPersonActive)
	assert.True(t, result.AdminOrganizationActive)
	assert.True(t, result.AdminPending)
	assert.Equal(t, testTime, result.AdminActiveSince)
	require.Len(t, result.Events, 2, "provision must record TenantCreated + UserCreated")
	assert.Equal(t, tenant.EventNameTenantCreated, result.Events[0].Name)

	slug := organizationtest.TenantSlug(t, "acme")
	savedTenant, err := tenants.BySlug(context.Background(), slug)
	require.NoError(t, err)
	assert.True(t, savedTenant.Status().IsActive())

	email := organizationtest.UserEmail(t, "admin@acme.com")
	admin, err := users.ByEmail(context.Background(), savedTenant.ID(), email)
	require.NoError(t, err)
	assert.Equal(t, user.RoleAdmin, admin.Role(), "the seeded admin must have the admin role")
	assert.Equal(t, savedTenant.ID().String(), admin.TenantID().String())
	assert.False(t, admin.IsActive(), "the administrator cannot enter until a password is given to them")
	assert.True(t, admin.IsPending())
}

func TestExecuteRejectsDuplicateSlug(t *testing.T) {
	handler, _, _ := newHandler()

	first, err := provision.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), first)
	require.NoError(t, err)

	second, err := provision.NewCommand("acme", "Acme Two", "other@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), second)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenant.ErrSlugTaken)
}

func TestExecuteRejectsInvalidSlug(t *testing.T) {
	handler, _, _ := newHandler()

	cmd, err := provision.NewCommand("ACME corp!", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err, "domain rejects a slug with whitespace and uppercase")
	assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestExecuteRejectsInvalidAdminEmail(t *testing.T) {
	handler, _, _ := newHandler()

	cmd, err := provision.NewCommand("acme", "Acme", "not-an-email", "Administrator", testTime)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err, "domain rejects a malformed admin email")
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name                                string
		slug, displayName, email, adminName string
		at                                  time.Time
	}{
		{name: "empty slug", displayName: "Acme", email: "a@b.com", adminName: "Admin", at: testTime},
		{name: "empty display name", slug: "acme", email: "a@b.com", adminName: "Admin", at: testTime},
		{name: "empty admin email", slug: "acme", displayName: "Acme", adminName: "Admin", at: testTime},
		{name: "empty admin name", slug: "acme", displayName: "Acme", email: "a@b.com", at: testTime},
		{name: "zero time", slug: "acme", displayName: "Acme", email: "a@b.com", adminName: "Admin", at: time.Time{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := provision.NewCommand(tc.slug, tc.displayName, tc.email, tc.adminName, tc.at)
			require.Error(t, err)
			assert.ErrorIs(t, err, provision.ErrInvalidCommand)
		})
	}
}
