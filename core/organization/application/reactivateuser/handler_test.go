package reactivateuser_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/reactivateuser"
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

func TestExecuteActivatesTheUserAgain(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	member := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleViewer)
	stored, err := users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime))
	stored.ClearEvents()
	require.NoError(t, users.Save(context.Background(), stored))

	cmd, err := reactivateuser.NewCommand(tenantID.String(), member.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := reactivateuser.NewHandler(users).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, member.ID().String(), result.UserID)
	assert.Equal(t, "viewer", result.Role)
	assert.True(t, result.IsActive)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserReactivated, result.Events[0].Name)
	got, err := users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, got.IsActive())
}

func TestExecuteRejectsAnActiveUser(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	member := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleViewer)
	cmd, err := reactivateuser.NewCommand(tenantID.String(), member.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)

	_, err = reactivateuser.NewHandler(users).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestExecuteRejectsMissingUserAndOneOfAnotherOrganization(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	stranger := seedMember(t, users, tenant.NewTenantID(uuid.New()), "alice@example.com", uservo.RoleViewer)

	for _, id := range []string{uuid.NewString(), stranger.ID().String()} {
		cmd, err := reactivateuser.NewCommand(tenantID.String(), id, testTime.Add(time.Hour))
		require.NoError(t, err)
		_, err = reactivateuser.NewHandler(users).Execute(context.Background(), cmd)
		require.ErrorIs(t, err, user.ErrUserNotFound)
	}
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := reactivateuser.NewCommand("", uuid.NewString(), testTime)
	require.ErrorIs(t, err, reactivateuser.ErrInvalidCommand)

	_, err = reactivateuser.NewCommand(uuid.NewString(), "not-a-uuid", testTime)
	require.ErrorIs(t, err, reactivateuser.ErrInvalidCommand)

	_, err = reactivateuser.NewCommand(uuid.NewString(), uuid.NewString(), time.Time{})
	require.ErrorIs(t, err, reactivateuser.ErrInvalidCommand)
}
