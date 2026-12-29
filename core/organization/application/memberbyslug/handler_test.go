package memberbyslug_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/memberview"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func provisioned(t *testing.T) (*memberbyslug.Handler, provision.Result, *memorg.UserRepository) {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	cmd, err := provision.NewCommand("acme", "Acme", "Admin@Acme.com", "Administrator", testTime)
	require.NoError(t, err)
	result, err := provision.NewHandler(memorg.NewProvisioner(tenants, users)).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return memberbyslug.NewHandler(memorg.NewMemberLookup(tenants, users)), result, users
}

func TestExecuteFindsTheMemberOfTheOrganizationByEmail(t *testing.T) {
	handler, created, users := provisioned(t)
	organizationtest.Admit(t, users, created.AdminUserID, testTime)
	query, err := memberbyslug.NewQuery("acme", "ADMIN@acme.com")
	require.NoError(t, err)

	found, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, created.AdminUserID, found.UserID)
	assert.Equal(t, created.TenantID, found.TenantID)
	assert.Equal(t, "admin@acme.com", found.Email)
	assert.Equal(t, "admin", found.Role)
	assert.True(t, found.Admitted)
	assert.True(t, found.PersonActive)
	assert.True(t, found.OrganizationActive)
	assert.Equal(t, testTime, found.ActiveSince)
}

func TestExecuteSaysWhichPartIsMissing(t *testing.T) {
	handler, _, _ := provisioned(t)

	noTenant, err := memberbyslug.NewQuery("other", "admin@acme.com")
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), noTenant)
	require.ErrorIs(t, err, memberview.ErrTenantNotFound)

	noUser, err := memberbyslug.NewQuery("acme", "nobody@acme.com")
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), noUser)
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
}

func TestNewQueryRefusesEmptyParts(t *testing.T) {
	_, err := memberbyslug.NewQuery(" ", "a@b.com")
	require.ErrorIs(t, err, memberbyslug.ErrInvalidQuery)
	_, err = memberbyslug.NewQuery("acme", "")
	require.ErrorIs(t, err, memberbyslug.ErrInvalidQuery)
}

func TestExecuteDoesNotAdmitAMemberWhoHasNoPasswordYetAndSaysSo(t *testing.T) {
	handler, _, _ := provisioned(t)
	query, err := memberbyslug.NewQuery("acme", "admin@acme.com")
	require.NoError(t, err)

	found, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.True(t, found.Pending)
}

func TestNewHandlerPanicsOnNilFinder(t *testing.T) {
	assert.Panics(t, func() { memberbyslug.NewHandler(nil) })
}
