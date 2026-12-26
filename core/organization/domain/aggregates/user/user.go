package user

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/domain/event"
)

type User struct {
	id             uservo.UserID
	tenantID       tenant.TenantID
	email          uservo.Email
	displayName    uservo.DisplayName
	role           uservo.Role
	passwordHash   uservo.PasswordHash
	passwordChange uservo.PasswordChange
	isActive       bool
	createdAt      time.Time
	lastLoginAt    time.Time
	events         []event.DomainEvent
}

func NewUser(
	tenantID tenant.TenantID,
	email uservo.Email,
	displayName uservo.DisplayName,
	role uservo.Role,
	passwordHash uservo.PasswordHash,
	passwordChange uservo.PasswordChange,
	createdAt time.Time,
) (User, error) {
	if err := validateUserFields(displayName, createdAt); err != nil {
		return User{}, err
	}
	userID := uservo.NewUserID(uuid.New())
	return User{
		id:             userID,
		tenantID:       tenantID,
		email:          email,
		displayName:    displayName,
		role:           role,
		passwordHash:   passwordHash,
		passwordChange: passwordChange,
		isActive:       true,
		createdAt:      createdAt,
		events:         []event.DomainEvent{NewUserCreated(userID, tenantID, email, role, passwordChange, createdAt)},
	}, nil
}

func ReconstituteUser(
	userID uservo.UserID,
	tenantID tenant.TenantID,
	email uservo.Email,
	displayName string,
	role uservo.Role,
	passwordHash uservo.PasswordHash,
	mustChangePassword bool,
	isActive bool,
	createdAt time.Time,
	lastLoginAt time.Time,
) (User, error) {
	displayNameVO, err := uservo.NewDisplayName(displayName)
	if err != nil {
		return User{}, err
	}
	if err := validateUserFields(displayNameVO, createdAt); err != nil {
		return User{}, err
	}
	return User{
		id:             userID,
		tenantID:       tenantID,
		email:          email,
		displayName:    displayNameVO,
		role:           role,
		passwordHash:   passwordHash,
		passwordChange: uservo.NewPasswordChange(mustChangePassword),
		isActive:       isActive,
		createdAt:      createdAt,
		lastLoginAt:    lastLoginAt,
	}, nil
}

func validateUserFields(displayName uservo.DisplayName, createdAt time.Time) error {
	if displayName.IsZero() {
		return fmt.Errorf("%w: display name must not be empty", uservo.ErrInvalidUser)
	}
	if createdAt.IsZero() {
		return fmt.Errorf("%w: createdAt must not be zero", uservo.ErrInvalidUser)
	}
	return nil
}

func (u *User) ID() uservo.UserID                 { return u.id }
func (u *User) TenantID() tenant.TenantID         { return u.tenantID }
func (u *User) Email() uservo.Email               { return u.email }
func (u *User) DisplayName() string               { return u.displayName.String() }
func (u *User) Role() uservo.Role                 { return u.role }
func (u *User) PasswordHash() uservo.PasswordHash { return u.passwordHash }
func (u *User) MustChangePassword() bool          { return u.passwordChange.IsRequired() }
func (u *User) IsActive() bool                    { return u.isActive }
func (u *User) CreatedAt() time.Time              { return u.createdAt }
func (u *User) LastLoginAt() time.Time            { return u.lastLoginAt }

func (u *User) ChangePassword(newHash uservo.PasswordHash, occurredAt time.Time) error {
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	u.passwordHash = newHash
	u.passwordChange = uservo.PasswordChangeNotRequired
	u.events = append(u.events, NewPasswordChanged(u.id, occurredAt))
	return nil
}

func (u *User) Deactivate(occurredAt time.Time) error {
	if !u.isActive {
		return fmt.Errorf("%w: user is already inactive", uservo.ErrInvalidUser)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	u.isActive = false
	u.events = append(u.events, NewUserDeactivated(u.id, occurredAt))
	return nil
}

func (u *User) TouchLogin(at time.Time) error {
	if at.IsZero() {
		return fmt.Errorf("%w: login timestamp must not be zero", uservo.ErrInvalidUser)
	}
	u.lastLoginAt = at
	return nil
}

func (u *User) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(u.events))
	copy(copied, u.events)
	return copied
}

func (u *User) ClearEvents() {
	u.events = nil
}
