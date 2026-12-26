package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func TestNewUserRefusesEmptyValueObjects(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tenantID := tenantvo.NewTenantID(uuid.New())
	email, err := uservo.NewEmail("a@example.com")
	require.NoError(t, err)
	name := organizationtest.UserDisplayName(t, "Alice")
	tests := map[string]func() (user.User, error){
		"tenant id": func() (user.User, error) {
			return user.NewUser(tenantvo.TenantID{}, email, name, uservo.RoleAdmin, at)
		},
		"email": func() (user.User, error) { return user.NewUser(tenantID, uservo.Email{}, name, uservo.RoleAdmin, at) },
		"display name": func() (user.User, error) {
			return user.NewUser(tenantID, email, uservo.DisplayName{}, uservo.RoleAdmin, at)
		},
		"role": func() (user.User, error) { return user.NewUser(tenantID, email, name, uservo.Role{}, at) },
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := build()
			require.ErrorIs(t, err, uservo.ErrInvalidUser)
		})
	}
}
