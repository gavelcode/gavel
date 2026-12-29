package memberbyemail_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestExecuteFindsTheMemberOfATenantByEmail(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	cmd, err := provision.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	created, err := provision.NewHandler(memorg.NewProvisioner(tenants, users)).Execute(context.Background(), cmd)
	require.NoError(t, err)
	organizationtest.Admit(t, users, created.AdminUserID, testTime)
	query, err := memberbyemail.NewQuery(created.TenantID, "Admin@Acme.com")
	require.NoError(t, err)

	found, err := memberbyemail.NewHandler(tenants, users).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, created.AdminUserID, found.UserID)
	assert.Equal(t, "admin", found.Role)
	assert.True(t, found.Admitted)
	assert.True(t, found.PersonActive)
	assert.True(t, found.OrganizationActive)
	assert.Equal(t, testTime, found.ActiveSince)
}

func TestExecuteDoesNotFindTheMemberOfAnotherTenant(t *testing.T) {
	users := memorg.NewUserRepository()
	query, err := memberbyemail.NewQuery(uuid.NewString(), "admin@acme.com")
	require.NoError(t, err)

	_, err = memberbyemail.NewHandler(memorg.NewTenantRepository(), users).Execute(context.Background(), query)

	assert.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestNewQueryRefusesWhatIsNotAnIDOrEmail(t *testing.T) {
	_, err := memberbyemail.NewQuery("not-a-uuid", "a@b.com")
	require.ErrorIs(t, err, memberbyemail.ErrInvalidQuery)
	_, err = memberbyemail.NewQuery(uuid.NewString(), " ")
	require.ErrorIs(t, err, memberbyemail.ErrInvalidQuery)
}

func TestExecuteDoesNotAdmitAMemberWhoHasNoPasswordYetAndSaysSo(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	cmd, err := provision.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	created, err := provision.NewHandler(memorg.NewProvisioner(tenants, users)).Execute(context.Background(), cmd)
	require.NoError(t, err)
	query, err := memberbyemail.NewQuery(created.TenantID, "admin@acme.com")
	require.NoError(t, err)

	found, err := memberbyemail.NewHandler(tenants, users).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.True(t, found.Pending)
}
