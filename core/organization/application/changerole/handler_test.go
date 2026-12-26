package changerole_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/changerole"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func seedMember(t *testing.T, users *memorg.UserRepository, tenantID tenant.TenantID, email string, role uservo.Role) user.User {
	t.Helper()
	created, err := user.NewUser(tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, "Alice"), role, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, users.Save(context.Background(), created))
	return created
}

func TestExecuteChangesTheRole(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	member := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleViewer)

	cmd, err := changerole.NewCommand(tenantID.String(), member.ID().String(), "maintainer", testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := changerole.NewHandler(users).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, member.ID().String(), result.UserID)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.Equal(t, "maintainer", result.Role)
	assert.True(t, result.IsActive)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserRoleChanged, result.Events[0].Name)
	got, err := users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().Equal(uservo.RoleMaintainer))
}

func TestExecuteToTheRoleTheUserHasChangesNothing(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	member := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleViewer)

	cmd, err := changerole.NewCommand(tenantID.String(), member.ID().String(), "viewer", testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := changerole.NewHandler(users).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.Events)
	assert.Equal(t, "viewer", result.Role)
}

func TestExecuteRefusesToTakeTheRoleFromTheLastAdministrator(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	last := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleAdmin)

	cmd, err := changerole.NewCommand(tenantID.String(), last.ID().String(), "viewer", testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = changerole.NewHandler(users).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, user.ErrLastAdministrator)
	got, err := users.ByID(context.Background(), last.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().IsAdmin())
}

func TestExecuteRejectsMissingUserAndOneOfAnotherOrganization(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	stranger := seedMember(t, users, tenant.NewTenantID(uuid.New()), "alice@example.com", uservo.RoleViewer)

	for _, id := range []string{uuid.NewString(), stranger.ID().String()} {
		cmd, err := changerole.NewCommand(tenantID.String(), id, "admin", testTime.Add(time.Hour))
		require.NoError(t, err)
		_, err = changerole.NewHandler(users).Execute(context.Background(), cmd)
		require.ErrorIs(t, err, user.ErrUserNotFound)
	}
	got, err := users.ByID(context.Background(), stranger.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().Equal(uservo.RoleViewer))
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := changerole.NewCommand("", uuid.NewString(), "admin", testTime)
	require.ErrorIs(t, err, changerole.ErrInvalidCommand)

	_, err = changerole.NewCommand(uuid.NewString(), "not-a-uuid", "admin", testTime)
	require.ErrorIs(t, err, changerole.ErrInvalidCommand)

	_, err = changerole.NewCommand(uuid.NewString(), uuid.NewString(), "owner", testTime)
	require.ErrorIs(t, err, changerole.ErrInvalidCommand)

	_, err = changerole.NewCommand(uuid.NewString(), uuid.NewString(), "", testTime)
	require.ErrorIs(t, err, changerole.ErrInvalidCommand)

	_, err = changerole.NewCommand(uuid.NewString(), uuid.NewString(), "admin", time.Time{})
	require.ErrorIs(t, err, changerole.ErrInvalidCommand)
}
