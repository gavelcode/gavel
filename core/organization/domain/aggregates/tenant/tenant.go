package tenant

import (
	"fmt"
	"time"

	"github.com/google/uuid"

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
	tenantID := tenantvo.NewTenantID(uuid.New())
	created := Tenant{
		id:          tenantID,
		slug:        slug,
		displayName: displayName,
		status:      tenantvo.StatusActive,
		createdAt:   createdAt,
		activeSince: createdAt,
	}
	if err := created.check(); err != nil {
		return Tenant{}, err
	}
	created.events = []event.DomainEvent{NewTenantCreated(tenantID, slug, displayName, createdAt)}
	return created, nil
}

func ReconstituteTenant(tenantID tenantvo.TenantID, slug tenantvo.Slug, displayName string, status tenantvo.Status, createdAt, activeSince time.Time) (Tenant, error) {
	displayNameVO, err := tenantvo.NewDisplayName(displayName)
	if err != nil {
		return Tenant{}, fmt.Errorf("parse display name: %w", err)
	}
	stored := Tenant{
		id:          tenantID,
		slug:        slug,
		displayName: displayNameVO,
		status:      status,
		createdAt:   createdAt,
		activeSince: activeSince,
	}
	if err := stored.check(); err != nil {
		return Tenant{}, err
	}
	return stored, nil
}

func (t *Tenant) check() error {
	if t.id.IsZero() {
		return fmt.Errorf("%w: id must not be empty", tenantvo.ErrInvalidTenant)
	}
	if t.slug.IsZero() {
		return fmt.Errorf("%w: slug must not be empty", tenantvo.ErrInvalidTenant)
	}
	if t.displayName.IsZero() {
		return fmt.Errorf("%w: display name must not be empty", tenantvo.ErrInvalidTenant)
	}
	if t.status.IsZero() {
		return fmt.Errorf("%w: status must not be empty", tenantvo.ErrInvalidTenant)
	}
	if t.createdAt.IsZero() {
		return fmt.Errorf("%w: createdAt must not be zero", tenantvo.ErrInvalidTenant)
	}
	if t.activeSince.IsZero() {
		return fmt.Errorf("%w: activeSince must not be zero", tenantvo.ErrInvalidTenant)
	}
	return nil
}

func (t *Tenant) ID() tenantvo.TenantID   { return t.id }
func (t *Tenant) Slug() tenantvo.Slug     { return t.slug }
func (t *Tenant) DisplayName() string     { return t.displayName.String() }
func (t *Tenant) Status() tenantvo.Status { return t.status }
func (t *Tenant) CreatedAt() time.Time    { return t.createdAt }
func (t *Tenant) ActiveSince() time.Time  { return t.activeSince }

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
