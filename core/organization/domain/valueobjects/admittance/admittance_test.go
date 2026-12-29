package admittance_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/admittance"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

var (
	organizationSince = time.Date(2026, time.June, 1, 9, 0, 0, 0, time.UTC)
	personSince       = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	acme              = tenantvo.NewTenantID(uuid.New())
)

func TestAnActivePersonOfAnActiveOrganizationIsAdmitted(t *testing.T) {
	admitted := admittance.New(acme, tenantvo.StatusActive, organizationSince, acme, true, personSince)

	assert.True(t, admitted.Admits())
}

func TestNobodyIsAdmittedWhileTheOrganizationIsSuspended(t *testing.T) {
	admitted := admittance.New(acme, tenantvo.StatusSuspended, organizationSince, acme, true, personSince)

	assert.False(t, admitted.Admits())
}

func TestAnInactivePersonIsNotAdmitted(t *testing.T) {
	admitted := admittance.New(acme, tenantvo.StatusActive, organizationSince, acme, false, personSince)

	assert.False(t, admitted.Admits())
}

func TestAPersonOfAnotherOrganizationIsNotAdmitted(t *testing.T) {
	other := tenantvo.NewTenantID(uuid.New())

	admitted := admittance.New(acme, tenantvo.StatusActive, organizationSince, other, true, personSince)

	assert.False(t, admitted.Admits())
}

func TestNobodyIsAdmittedByAnOrganizationThatSaysNothing(t *testing.T) {
	admitted := admittance.New(tenantvo.TenantID{}, tenantvo.StatusActive, organizationSince, tenantvo.TenantID{}, true, personSince)

	assert.False(t, admitted.Admits())
}

func TestTheAdmittanceIsAsOldAsTheLaterOfThePersonAndTheOrganization(t *testing.T) {
	later := admittance.New(acme, tenantvo.StatusActive, organizationSince, acme, true, personSince)
	earlier := admittance.New(acme, tenantvo.StatusActive, personSince, acme, true, organizationSince)

	assert.Equal(t, personSince, later.Since())
	assert.Equal(t, personSince, earlier.Since())
}
