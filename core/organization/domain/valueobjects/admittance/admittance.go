package admittance

import (
	"time"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Admittance struct {
	organization       tenantvo.TenantID
	status             tenantvo.Status
	organizationSince  time.Time
	personOrganization tenantvo.TenantID
	personActive       bool
	personSince        time.Time
}

func New(
	organization tenantvo.TenantID, status tenantvo.Status, organizationSince time.Time,
	personOrganization tenantvo.TenantID, personActive bool, personSince time.Time,
) Admittance {
	return Admittance{
		organization: organization, status: status, organizationSince: organizationSince,
		personOrganization: personOrganization, personActive: personActive, personSince: personSince,
	}
}

func (a Admittance) Admits() bool {
	return !a.organization.IsZero() && a.status.IsActive() && a.personActive && a.personOrganization.Equal(a.organization)
}

func (a Admittance) Since() time.Time {
	if a.personSince.After(a.organizationSince) {
		return a.personSince
	}
	return a.organizationSince
}
