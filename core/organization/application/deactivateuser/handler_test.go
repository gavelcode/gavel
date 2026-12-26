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
	organizationtest "github.com/usegavel/gavel/core/organization/organizationtest"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

func seedUser(t *testing.T, users *memorg.UserRepository) user.User {
	t.Helper()
	tenantID := tenant.NewTenantID(uuid.New())
	email := organizationtest.UserEmail(t, "alice@example.com")
	foundUser, err := user.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	foundUser.ClearEvents()
	require.NoError(t, users.Save(context.Background(), foundUser))
	return foundUser
}

func TestExecuteDeactivatesTheUser(t *testing.T) {
	users := memorg.NewUserRepository()
	foundUser := seedUser(t, users)

	cmd, err := deactivateuser.NewCommand(foundUser.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, foundUser.ID().String(), result.UserID)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserDeactivated, result.Events[0].Name)

	got, err := users.ByID(context.Background(), foundUser.ID())
	require.NoError(t, err)
	assert.False(t, got.IsActive())
}

func TestExecuteRejectsMissingUser(t *testing.T) {
	users := memorg.NewUserRepository()
	cmd, err := deactivateuser.NewCommand(uuid.NewString(), testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestExecuteRejectsAlreadyInactive(t *testing.T) {
	users := memorg.NewUserRepository()
	foundUser := seedUser(t, users)

	cmd, err := deactivateuser.NewCommand(foundUser.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := deactivateuser.NewCommand("", testTime)
	require.Error(t, err)
	require.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)

	_, err = deactivateuser.NewCommand(uuid.NewString(), time.Time{})
	require.Error(t, err)
	require.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)
}
