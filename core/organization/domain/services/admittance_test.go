package services_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/services"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var admittanceTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func newOrganization(t *testing.T, slug string) tenant.Tenant {
	t.Helper()
	created, err := tenant.NewTenant(organizationtest.TenantSlug(t, slug), organizationtest.TenantDisplayName(t, "Acme"), admittanceTime)
	require.NoError(t, err)
	return created
}

func newMember(t *testing.T, of tenant.Tenant) user.User {
	t.Helper()
	member, err := user.NewUser(of.ID(), organizationtest.UserEmail(t, "alice@example.com"), organizationtest.UserDisplayName(t, "Alice"), uservo.RoleViewer, admittanceTime)
	require.NoError(t, err)
	return member
}

func TestAnActiveMemberOfAnActiveOrganizationIsAdmitted(t *testing.T) {
	acme := newOrganization(t, "acme")

	assert.True(t, services.AdmittanceOf(acme, newMember(t, acme)).Admits())
}

func TestNobodyIsAdmittedWhileTheOrganizationIsSuspended(t *testing.T) {
	acme := newOrganization(t, "acme")
	member := newMember(t, acme)
	require.NoError(t, acme.Suspend(admittanceTime.Add(1)))

	assert.False(t, services.AdmittanceOf(acme, member).Admits())
}

func TestADeactivatedMemberIsNotAdmitted(t *testing.T) {
	acme := newOrganization(t, "acme")
	member := newMember(t, acme)
	require.NoError(t, member.Deactivate(organizationtest.OtherAdministrators(t, 1), admittanceTime.Add(1)))

	assert.False(t, services.AdmittanceOf(acme, member).Admits())
}

func TestAMemberOfAnotherOrganizationIsNotAdmitted(t *testing.T) {
	acme := newOrganization(t, "acme")
	other := newOrganization(t, "other")

	assert.False(t, services.AdmittanceOf(acme, newMember(t, other)).Admits())
}

func TestTheAdmittanceIsAsOldAsTheLaterOfTheMemberAndTheOrganizationReturning(t *testing.T) {
	acme := newOrganization(t, "acme")
	member := newMember(t, acme)
	back := admittanceTime.Add(2 * time.Hour)
	require.NoError(t, acme.Suspend(admittanceTime.Add(time.Hour)))
	require.NoError(t, acme.Activate(back))

	assert.Equal(t, back, services.AdmittanceOf(acme, member).Since())
}

func TestTheAdmittanceIsAsOldAsTheLaterOfTheirOwnActivationAndTheOneOfTheOrganization(t *testing.T) {
	acme := newOrganization(t, "acme")
	member := newMember(t, acme)
	assert.Equal(t, admittanceTime, services.AdmittanceOf(acme, member).Since(), "both are active since the same moment")

	require.NoError(t, member.Deactivate(organizationtest.OtherAdministrators(t, 1), admittanceTime.Add(3*time.Hour)))
	laterStill := admittanceTime.Add(4 * time.Hour)
	require.NoError(t, member.Reactivate(laterStill))
	assert.Equal(t, laterStill, services.AdmittanceOf(acme, member).Since(), "the member came back after the organization")
}
