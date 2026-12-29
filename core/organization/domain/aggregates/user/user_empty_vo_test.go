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
	createdAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tenantID := tenantvo.NewTenantID(uuid.New())
	email := organizationtest.UserEmail(t, "a@example.com")
	name := organizationtest.UserDisplayName(t, "Alice")
	tests := map[string]func() (user.User, error){
		"tenant id": func() (user.User, error) {
			return user.NewUser(tenantvo.TenantID{}, email, name, uservo.RoleAdmin, createdAt)
		},
		"email": func() (user.User, error) {
			return user.NewUser(tenantID, uservo.Email{}, name, uservo.RoleAdmin, createdAt)
		},
		"display name": func() (user.User, error) {
			return user.NewUser(tenantID, email, uservo.DisplayName{}, uservo.RoleAdmin, createdAt)
		},
		"role": func() (user.User, error) { return user.NewUser(tenantID, email, name, uservo.Role{}, createdAt) },
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := build()
			require.ErrorIs(t, err, uservo.ErrInvalidUser)
		})
	}
}

func TestReconstituteUserRefusesWhatANewUserCouldNotBe(t *testing.T) {
	moment := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	identity := uservo.NewUserID(uuid.New())
	tenantID := tenantvo.NewTenantID(uuid.New())
	email := organizationtest.UserEmail(t, "a@example.com")
	tests := map[string]func() (user.User, error){
		"id": func() (user.User, error) {
			return user.ReconstituteUser(uservo.UserID{}, tenantID, email, "Alice", uservo.RoleAdmin, true, false, moment, moment, 1)
		},
		"tenant id": func() (user.User, error) {
			return user.ReconstituteUser(identity, tenantvo.TenantID{}, email, "Alice", uservo.RoleAdmin, true, false, moment, moment, 1)
		},
		"email": func() (user.User, error) {
			return user.ReconstituteUser(identity, tenantID, uservo.Email{}, "Alice", uservo.RoleAdmin, true, false, moment, moment, 1)
		},
		"role": func() (user.User, error) {
			return user.ReconstituteUser(identity, tenantID, email, "Alice", uservo.Role{}, true, false, moment, moment, 1)
		},
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := build()
			require.ErrorIs(t, err, uservo.ErrInvalidUser)
		})
	}
}
