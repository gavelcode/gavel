package deactivateuser_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/deactivateuser"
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

func TestExecuteDeactivatesTheUser(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	seedMember(t, users, tenantID, "keeps@example.com", uservo.RoleAdmin)
	member := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleAdmin)

	cmd, err := deactivateuser.NewCommand(tenantID.String(), member.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := deactivateuser.NewHandler(users).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, member.ID().String(), result.UserID)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.Equal(t, "Alice", result.DisplayName)
	assert.Equal(t, "admin", result.Role)
	assert.False(t, result.IsActive)
	assert.Equal(t, testTime, result.CreatedAt)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserDeactivated, result.Events[0].Name)
	got, err := users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.False(t, got.IsActive())
}

func TestExecuteRefusesToLeaveTheOrganizationWithoutAnAdministrator(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	seedMember(t, users, tenantID, "viewer@example.com", uservo.RoleViewer)
	last := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleAdmin)

	cmd, err := deactivateuser.NewCommand(tenantID.String(), last.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, user.ErrLastAdministrator)
	got, err := users.ByID(context.Background(), last.ID())
	require.NoError(t, err)
	assert.True(t, got.IsActive())
}

func TestExecuteRejectsMissingUserAndOneOfAnotherOrganization(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	stranger := seedMember(t, users, tenant.NewTenantID(uuid.New()), "alice@example.com", uservo.RoleViewer)

	for _, id := range []string{uuid.NewString(), stranger.ID().String()} {
		cmd, err := deactivateuser.NewCommand(tenantID.String(), id, testTime.Add(time.Hour))
		require.NoError(t, err)
		_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
		require.ErrorIs(t, err, user.ErrUserNotFound)
	}
	got, err := users.ByID(context.Background(), stranger.ID())
	require.NoError(t, err)
	assert.True(t, got.IsActive())
}

func TestExecuteRejectsAlreadyInactive(t *testing.T) {
	users := memorg.NewUserRepository()
	tenantID := tenant.NewTenantID(uuid.New())
	member := seedMember(t, users, tenantID, "alice@example.com", uservo.RoleViewer)
	cmd, err := deactivateuser.NewCommand(tenantID.String(), member.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := deactivateuser.NewCommand(uuid.NewString(), "", testTime)
	require.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)

	_, err = deactivateuser.NewCommand(uuid.NewString(), uuid.NewString(), time.Time{})
	require.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)
}
