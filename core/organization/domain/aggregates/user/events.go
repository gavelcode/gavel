package user

import (
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const (
	EventNameUserCreated      = "organization.user_created"
	EventNameUserActivated    = "organization.user_activated"
	EventNameUserDeactivated  = "organization.user_deactivated"
	EventNameUserReactivated  = "organization.user_reactivated"
	EventNameUserRoleChanged  = "organization.user_role_changed"
	EventNameUserEmailChanged = "organization.user_email_changed"
)

type UserCreated struct {
	userID     uservo.UserID
	tenantID   tenant.TenantID
	email      uservo.Email
	role       uservo.Role
	occurredAt time.Time
}

func NewUserCreated(userID uservo.UserID, tenantID tenant.TenantID, email uservo.Email, role uservo.Role, occurredAt time.Time) UserCreated {
	return UserCreated{
		userID:     userID,
		tenantID:   tenantID,
		email:      email,
		role:       role,
		occurredAt: occurredAt,
	}
}

func (e UserCreated) EventName() string         { return EventNameUserCreated }
func (e UserCreated) OccurredAt() time.Time     { return e.occurredAt }
func (e UserCreated) UserID() uservo.UserID     { return e.userID }
func (e UserCreated) TenantID() tenant.TenantID { return e.tenantID }
func (e UserCreated) Email() uservo.Email       { return e.email }
func (e UserCreated) Role() uservo.Role         { return e.role }

type UserActivated struct {
	userID     uservo.UserID
	occurredAt time.Time
}

func NewUserActivated(userID uservo.UserID, occurredAt time.Time) UserActivated {
	return UserActivated{userID: userID, occurredAt: occurredAt}
}

func (e UserActivated) EventName() string     { return EventNameUserActivated }
func (e UserActivated) OccurredAt() time.Time { return e.occurredAt }
func (e UserActivated) UserID() uservo.UserID { return e.userID }

type UserDeactivated struct {
	userID     uservo.UserID
	occurredAt time.Time
}

func NewUserDeactivated(userID uservo.UserID, occurredAt time.Time) UserDeactivated {
	return UserDeactivated{userID: userID, occurredAt: occurredAt}
}

func (e UserDeactivated) EventName() string     { return EventNameUserDeactivated }
func (e UserDeactivated) OccurredAt() time.Time { return e.occurredAt }
func (e UserDeactivated) UserID() uservo.UserID { return e.userID }

type UserReactivated struct {
	userID     uservo.UserID
	occurredAt time.Time
}

func NewUserReactivated(userID uservo.UserID, occurredAt time.Time) UserReactivated {
	return UserReactivated{userID: userID, occurredAt: occurredAt}
}

func (e UserReactivated) EventName() string     { return EventNameUserReactivated }
func (e UserReactivated) OccurredAt() time.Time { return e.occurredAt }
func (e UserReactivated) UserID() uservo.UserID { return e.userID }

type UserRoleChanged struct {
	userID     uservo.UserID
	previous   uservo.Role
	role       uservo.Role
	occurredAt time.Time
}

func NewUserRoleChanged(userID uservo.UserID, previous, role uservo.Role, occurredAt time.Time) UserRoleChanged {
	return UserRoleChanged{userID: userID, previous: previous, role: role, occurredAt: occurredAt}
}

func (e UserRoleChanged) EventName() string     { return EventNameUserRoleChanged }
func (e UserRoleChanged) OccurredAt() time.Time { return e.occurredAt }
func (e UserRoleChanged) UserID() uservo.UserID { return e.userID }
func (e UserRoleChanged) Previous() uservo.Role { return e.previous }
func (e UserRoleChanged) Role() uservo.Role     { return e.role }

type UserEmailChanged struct {
	userID     uservo.UserID
	previous   uservo.Email
	email      uservo.Email
	occurredAt time.Time
}

func NewUserEmailChanged(userID uservo.UserID, previous, email uservo.Email, occurredAt time.Time) UserEmailChanged {
	return UserEmailChanged{userID: userID, previous: previous, email: email, occurredAt: occurredAt}
}

func (e UserEmailChanged) EventName() string      { return EventNameUserEmailChanged }
func (e UserEmailChanged) OccurredAt() time.Time  { return e.occurredAt }
func (e UserEmailChanged) UserID() uservo.UserID  { return e.userID }
func (e UserEmailChanged) Previous() uservo.Email { return e.previous }
func (e UserEmailChanged) Email() uservo.Email    { return e.email }
