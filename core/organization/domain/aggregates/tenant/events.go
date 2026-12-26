package tenant

import (
	"time"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const (
	EventNameTenantCreated   = "organization.tenant_created"
	EventNameTenantSuspended = "organization.tenant_suspended"
	EventNameTenantActivated = "organization.tenant_activated"
)

type TenantCreated struct {
	tenantID    tenantvo.TenantID
	slug        tenantvo.Slug
	displayName tenantvo.DisplayName
	occurredAt  time.Time
}

func NewTenantCreated(tenantID tenantvo.TenantID, slug tenantvo.Slug, displayName tenantvo.DisplayName, occurredAt time.Time) TenantCreated {
	return TenantCreated{
		tenantID:    tenantID,
		slug:        slug,
		displayName: displayName,
		occurredAt:  occurredAt,
	}
}

func (e TenantCreated) EventName() string           { return EventNameTenantCreated }
func (e TenantCreated) OccurredAt() time.Time       { return e.occurredAt }
func (e TenantCreated) TenantID() tenantvo.TenantID { return e.tenantID }
func (e TenantCreated) Slug() tenantvo.Slug         { return e.slug }
func (e TenantCreated) DisplayName() string         { return e.displayName.String() }

type TenantSuspended struct {
	tenantID   tenantvo.TenantID
	occurredAt time.Time
}

func NewTenantSuspended(tenantID tenantvo.TenantID, occurredAt time.Time) TenantSuspended {
	return TenantSuspended{tenantID: tenantID, occurredAt: occurredAt}
}

func (e TenantSuspended) EventName() string           { return EventNameTenantSuspended }
func (e TenantSuspended) OccurredAt() time.Time       { return e.occurredAt }
func (e TenantSuspended) TenantID() tenantvo.TenantID { return e.tenantID }

type TenantActivated struct {
	tenantID   tenantvo.TenantID
	occurredAt time.Time
}

func NewTenantActivated(tenantID tenantvo.TenantID, occurredAt time.Time) TenantActivated {
	return TenantActivated{tenantID: tenantID, occurredAt: occurredAt}
}

func (e TenantActivated) EventName() string           { return EventNameTenantActivated }
func (e TenantActivated) OccurredAt() time.Time       { return e.occurredAt }
func (e TenantActivated) TenantID() tenantvo.TenantID { return e.tenantID }
