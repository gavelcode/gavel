package tenant

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/event"
)

type Tenant struct {
	id          tenantvo.TenantID
	slug        tenantvo.Slug
	displayName tenantvo.DisplayName
	status      tenantvo.Status
	createdAt   time.Time
	activeSince time.Time
	events      []event.DomainEvent
}

func NewTenant(slug tenantvo.Slug, displayName tenantvo.DisplayName, createdAt time.Time) (Tenant, error) {
	if slug.IsZero() {
		return Tenant{}, fmt.Errorf("%w: slug must not be empty", tenantvo.ErrInvalidTenant)
	}
	if displayName.IsZero() {
		return Tenant{}, fmt.Errorf("%w: display name must not be empty", tenantvo.ErrInvalidTenant)
	}
	if createdAt.IsZero() {
		return Tenant{}, fmt.Errorf("%w: createdAt must not be zero", tenantvo.ErrInvalidTenant)
	}
	tenantID := tenantvo.NewTenantID(uuid.New())
	return Tenant{
		id:          tenantID,
		slug:        slug,
		displayName: displayName,
		status:      tenantvo.StatusActive,
		createdAt:   createdAt,
		activeSince: createdAt,
		events:      []event.DomainEvent{NewTenantCreated(tenantID, slug, displayName, createdAt)},
	}, nil
}

func ReconstituteTenant(tenantID tenantvo.TenantID, slug tenantvo.Slug, displayName string, status tenantvo.Status, createdAt, activeSince time.Time) (Tenant, error) {
	displayNameVO, err := tenantvo.NewDisplayName(displayName)
	if err != nil {
		return Tenant{}, fmt.Errorf("parse display name: %w", err)
	}
	if createdAt.IsZero() {
		return Tenant{}, fmt.Errorf("%w: createdAt must not be zero", tenantvo.ErrInvalidTenant)
	}
	if activeSince.IsZero() {
		return Tenant{}, fmt.Errorf("%w: activeSince must not be zero", tenantvo.ErrInvalidTenant)
	}
	return Tenant{
		id:          tenantID,
		slug:        slug,
		displayName: displayNameVO,
		status:      status,
		createdAt:   createdAt,
		activeSince: activeSince,
	}, nil
}

func (t *Tenant) ID() tenantvo.TenantID   { return t.id }
func (t *Tenant) Slug() tenantvo.Slug     { return t.slug }
func (t *Tenant) DisplayName() string     { return t.displayName.String() }
func (t *Tenant) Status() tenantvo.Status { return t.status }
func (t *Tenant) CreatedAt() time.Time    { return t.createdAt }
func (t *Tenant) ActiveSince() time.Time  { return t.activeSince }

func (t *Tenant) Admits(member user.User) bool {
	return t.status.IsActive() && member.IsActive() && member.TenantID().Equal(t.id)
}

func (t *Tenant) AdmittingSince(member user.User) time.Time {
	if member.ActiveSince().After(t.activeSince) {
		return member.ActiveSince()
	}
	return t.activeSince
}

func (t *Tenant) Suspend(occurredAt time.Time) error {
	if !t.status.IsActive() {
		return fmt.Errorf("%w: tenant is not active", tenantvo.ErrInvalidTenant)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", tenantvo.ErrInvalidTenant)
	}
	t.status = tenantvo.StatusSuspended
	t.events = append(t.events, NewTenantSuspended(t.id, occurredAt))
	return nil
}

func (t *Tenant) Activate(occurredAt time.Time) error {
	if t.status.IsActive() {
		return fmt.Errorf("%w: tenant is already active", tenantvo.ErrInvalidTenant)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", tenantvo.ErrInvalidTenant)
	}
	t.status = tenantvo.StatusActive
	t.activeSince = occurredAt
	t.events = append(t.events, NewTenantActivated(t.id, occurredAt))
	return nil
}

func (t *Tenant) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(t.events))
	copy(copied, t.events)
	return copied
}

func (t *Tenant) ClearEvents() {
	t.events = nil
}
