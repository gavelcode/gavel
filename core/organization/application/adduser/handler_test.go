package adduser_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

type setup struct {
	tenants *memorg.TenantRepository
	users   *memorg.UserRepository
	tenant  tenant.Tenant
	handler *adduser.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()

	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	foundTenant, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme"), testTime)
	require.NoError(t, err)
	foundTenant.ClearEvents()
	require.NoError(t, tenants.Save(context.Background(), foundTenant))

	return &setup{
		tenants: tenants,
		users:   users,
		tenant:  foundTenant,
		handler: adduser.NewHandler(tenants, users),
	}
}

func TestExecuteCreatesUser(t *testing.T) {
	setup := newSetup(t)
	cmd, err := adduser.NewCommand(setup.tenant.ID().String(), "alice@example.com", "Alice", "admin", testTime)
	require.NoError(t, err)

	result, err := setup.handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.NotEmpty(t, result.UserID)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.Equal(t, "admin", result.Role)
	assert.False(t, result.Admitted, "a person just added cannot enter")
	assert.False(t, result.PersonActive)
	assert.True(t, result.OrganizationActive)
	assert.True(t, result.Pending)
	assert.Equal(t, testTime, result.ActiveSince)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserCreated, result.Events[0].Name)

	uid, err := uservo.ParseUserID(result.UserID)
	require.NoError(t, err)
	saved, err := setup.users.ByID(context.Background(), uid)
	require.NoError(t, err)
	assert.False(t, saved.IsActive(), "the person cannot enter until a password is given to them")
	assert.True(t, saved.IsPending())
}

func TestExecuteRejectsMissingTenant(t *testing.T) {
	setup := newSetup(t)
	cmd, err := adduser.NewCommand(uuid.NewString(), "alice@example.com", "Alice", "admin", testTime)
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenant.ErrTenantNotFound)
}

func TestExecuteRejectsSuspendedTenant(t *testing.T) {
	setup := newSetup(t)
	require.NoError(t, setup.tenant.Suspend(testTime.Add(time.Hour)))
	setup.tenant.ClearEvents()
	require.NoError(t, setup.tenants.Save(context.Background(), setup.tenant))

	cmd, err := adduser.NewCommand(setup.tenant.ID().String(), "alice@example.com", "Alice", "admin", testTime)
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestExecuteRejectsDuplicateEmailWithinTenant(t *testing.T) {
	setup := newSetup(t)
	cmd, err := adduser.NewCommand(setup.tenant.ID().String(), "alice@example.com", "Alice", "admin", testTime)
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	cmd2, err := adduser.NewCommand(setup.tenant.ID().String(), "alice@example.com", "Alice", "viewer", testTime)
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), cmd2)
	require.Error(t, err)
	assert.ErrorIs(t, err, user.ErrEmailAlreadyInUse)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		fn   func() (adduser.Command, error)
	}{
		{name: "empty tenant", fn: func() (adduser.Command, error) {
			return adduser.NewCommand("", "a@b.com", "A", "admin", testTime)
		}},
		{name: "empty email", fn: func() (adduser.Command, error) {
			return adduser.NewCommand(uuid.NewString(), "", "A", "admin", testTime)
		}},
		{name: "empty name", fn: func() (adduser.Command, error) {
			return adduser.NewCommand(uuid.NewString(), "a@b.com", "", "admin", testTime)
		}},
		{name: "empty role", fn: func() (adduser.Command, error) {
			return adduser.NewCommand(uuid.NewString(), "a@b.com", "A", "", testTime)
		}},
		{name: "zero time", fn: func() (adduser.Command, error) {
			return adduser.NewCommand(uuid.NewString(), "a@b.com", "A", "admin", time.Time{})
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.fn()
			require.Error(t, err)
			assert.ErrorIs(t, err, adduser.ErrInvalidCommand)
		})
	}
}
