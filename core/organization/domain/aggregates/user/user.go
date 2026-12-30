package user

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/event"
)

type User struct {
	id          uservo.UserID
	tenantID    tenant.TenantID
	email       uservo.Email
	displayName uservo.DisplayName
	role        uservo.Role
	isActive    bool
	pending     bool
	createdAt   time.Time
	activeSince time.Time
	version     int
	events      []event.DomainEvent
}

func NewUser(
	tenantID tenant.TenantID,
	email uservo.Email,
	displayName uservo.DisplayName,
	role uservo.Role,
	createdAt time.Time,
) (User, error) {
	userID := uservo.NewUserID(uuid.New())
	created := User{
		id:          userID,
		tenantID:    tenantID,
		email:       email,
		displayName: displayName,
		role:        role,
		isActive:    true,
		createdAt:   createdAt,
		activeSince: createdAt,
	}
	if err := created.check(); err != nil {
		return User{}, err
	}
	created.events = []event.DomainEvent{NewUserCreated(userID, tenantID, email, role, createdAt)}
	return created, nil
}

func NewPendingUser(
	tenantID tenant.TenantID,
	email uservo.Email,
	displayName uservo.DisplayName,
	role uservo.Role,
	createdAt time.Time,
) (User, error) {
	created, err := NewUser(tenantID, email, displayName, role, createdAt)
	if err != nil {
		return User{}, err
	}
	created.isActive = false
	created.pending = true
	return created, nil
}

func ReconstituteUser(
	userID uservo.UserID,
	tenantID tenant.TenantID,
	email uservo.Email,
	displayName string,
	role uservo.Role,
	isActive bool,
	pending bool,
	createdAt time.Time,
	activeSince time.Time,
	version int,
) (User, error) {
	displayNameVO, err := uservo.ReconstituteDisplayName(displayName)
	if err != nil {
		return User{}, fmt.Errorf("parse display name: %w", err)
	}
	stored := User{
		id:          userID,
		tenantID:    tenantID,
		email:       email,
		displayName: displayNameVO,
		role:        role,
		isActive:    isActive,
		pending:     pending,
		createdAt:   createdAt,
		activeSince: activeSince,
		version:     version,
	}
	if err := stored.check(); err != nil {
		return User{}, err
	}
	if pending && isActive {
		return User{}, fmt.Errorf("%w: a pending user cannot be active", uservo.ErrInvalidUser)
	}
	if version < 1 {
		return User{}, fmt.Errorf("%w: a stored user has a version of at least 1, got %d", uservo.ErrInvalidUser, version)
	}
	return stored, nil
}

func (u *User) check() error {
	if u.id.IsZero() {
		return fmt.Errorf("%w: id must not be empty", uservo.ErrInvalidUser)
	}
	if u.tenantID.IsZero() {
		return fmt.Errorf("%w: a user belongs to a tenant", uservo.ErrInvalidUser)
	}
	if u.email.IsZero() {
		return fmt.Errorf("%w: email must not be empty", uservo.ErrInvalidUser)
	}
	if u.role.IsZero() {
		return fmt.Errorf("%w: role must not be empty", uservo.ErrInvalidUser)
	}
	if u.displayName.IsZero() {
		return fmt.Errorf("%w: display name must not be empty", uservo.ErrInvalidUser)
	}
	if u.createdAt.IsZero() {
		return fmt.Errorf("%w: createdAt must not be zero", uservo.ErrInvalidUser)
	}
	if u.activeSince.IsZero() {
		return fmt.Errorf("%w: activeSince must not be zero", uservo.ErrInvalidUser)
	}
	return nil
}

func (u *User) ID() uservo.UserID         { return u.id }
func (u *User) TenantID() tenant.TenantID { return u.tenantID }
func (u *User) Email() uservo.Email       { return u.email }
func (u *User) DisplayName() string       { return u.displayName.String() }
func (u *User) Role() uservo.Role         { return u.role }
func (u *User) IsActive() bool            { return u.isActive }
func (u *User) IsPending() bool           { return u.pending }
func (u *User) CreatedAt() time.Time      { return u.createdAt }
func (u *User) ActiveSince() time.Time    { return u.activeSince }
func (u *User) Version() int              { return u.version }

func (u *User) ChangeRole(role uservo.Role, others uservo.OtherAdministrators, occurredAt time.Time) error {
	if role.IsZero() {
		return fmt.Errorf("%w: role must not be empty", uservo.ErrInvalidUser)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	if role.Equal(u.role) {
		return nil
	}
	if u.isActiveAdministrator() && others.None() {
		return fmt.Errorf("%w: %s is the only one", ErrLastAdministrator, u.email)
	}
	previous := u.role
	u.role = role
	u.events = append(u.events, NewUserRoleChanged(u.id, previous, role, occurredAt))
	return nil
}

func (u *User) ChangeEmail(email uservo.Email, occurredAt time.Time) error {
	if email.IsZero() {
		return fmt.Errorf("%w: email must not be empty", uservo.ErrInvalidUser)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	if email.Equal(u.email) {
		return nil
	}
	previous := u.email
	u.email = email
	u.events = append(u.events, NewUserEmailChanged(u.id, previous, email, occurredAt))
	return nil
}

func (u *User) Deactivate(others uservo.OtherAdministrators, occurredAt time.Time) error {
	if !u.isActive {
		return fmt.Errorf("%w: user is already inactive", uservo.ErrInvalidUser)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	if u.isActiveAdministrator() && others.None() {
		return fmt.Errorf("%w: %s is the only one", ErrLastAdministrator, u.email)
	}
	u.isActive = false
	u.events = append(u.events, NewUserDeactivated(u.id, occurredAt))
	return nil
}

func (u *User) Admit(occurredAt time.Time) error {
	if !u.pending {
		return nil
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	u.pending = false
	u.isActive = true
	u.activeSince = occurredAt
	u.events = append(u.events, NewUserActivated(u.id, occurredAt))
	return nil
}

func (u *User) Reactivate(occurredAt time.Time) error {
	if u.pending {
		return ErrNoPasswordYet
	}
	if u.isActive {
		return fmt.Errorf("%w: user is already active", uservo.ErrInvalidUser)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", uservo.ErrInvalidUser)
	}
	u.isActive = true
	u.activeSince = occurredAt
	u.events = append(u.events, NewUserReactivated(u.id, occurredAt))
	return nil
}

func (u *User) CheckMayChange(asker uservo.Permissions, role *uservo.Role, active *bool) error {
	roleAfter, activeAfter := u.role, u.isActive
	if role != nil {
		roleAfter = *role
	}
	if active != nil {
		activeAfter = *active
	}
	becomesAdministrator := !roleAfter.Equal(u.role) || (!u.isActive && activeAfter)
	if roleAfter.IsAdmin() && becomesAdministrator && !asker.Contains(uservo.PermissionMakeAdministrators) {
		return uservo.ErrNotAllowedToMakeAdministrators
	}
	return nil
}

func (u *User) isActiveAdministrator() bool { return u.isActive && u.role.IsAdmin() }

func (u *User) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(u.events))
	copy(copied, u.events)
	return copied
}

func (u *User) ClearEvents() {
	u.events = nil
}
