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
	email, _ := uservo.NewEmail("alice@example.com")
	hash, _ := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	foundUser, err := user.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, hash, organizationtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	foundUser.ClearEvents()
	require.NoError(t, users.Save(context.Background(), foundUser))
	return foundUser
}

func TestExecuteDeactivatesTheUser(t *testing.T) {
	users := memorg.NewUserRepository()
	foundUser := seedUser(t, users)

	cmd, _ := deactivateuser.NewCommand(foundUser.ID().String(), testTime.Add(time.Hour))
	result, err := deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, foundUser.ID().String(), result.UserID)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserDeactivated, result.Events[0].Name)

	got, _ := users.ByID(context.Background(), foundUser.ID())
	assert.False(t, got.IsActive())
}

func TestExecuteRejectsMissingUser(t *testing.T) {
	users := memorg.NewUserRepository()
	cmd, _ := deactivateuser.NewCommand(uuid.NewString(), testTime.Add(time.Hour))
	_, err := deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestExecuteRejectsAlreadyInactive(t *testing.T) {
	users := memorg.NewUserRepository()
	foundUser := seedUser(t, users)

	cmd, _ := deactivateuser.NewCommand(foundUser.ID().String(), testTime.Add(time.Hour))
	_, err := deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = deactivateuser.NewHandler(users).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := deactivateuser.NewCommand("", testTime)
	require.Error(t, err)
	assert.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)

	_, err = deactivateuser.NewCommand(uuid.NewString(), time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)
}
