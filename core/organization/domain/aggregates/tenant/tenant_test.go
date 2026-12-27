package tenant_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var orgTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func mustTenantSlug(t *testing.T, raw string) tenantvo.Slug {
	t.Helper()
	slug, err := tenantvo.NewSlug(raw)
	require.NoError(t, err)
	return slug
}

func TestNewTenant(t *testing.T) {
	slug := mustTenantSlug(t, "acme")
	tests := []struct {
		name        string
		displayName string
		createdAt   time.Time
		wantErr     bool
	}{
		{name: "valid", displayName: "Acme Corp", createdAt: orgTestTime},
		{name: "trimmed display name", displayName: "  Acme Corp  ", createdAt: orgTestTime},
		{name: "empty display name rejected", displayName: "", createdAt: orgTestTime, wantErr: true},
		{name: "whitespace display name rejected", displayName: "   ", createdAt: orgTestTime, wantErr: true},
		{name: "zero createdAt rejected", displayName: "Acme Corp", createdAt: time.Time{}, wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			displayName, nameErr := tenantvo.NewDisplayName(tcase.displayName)
			if nameErr != nil {
				require.True(t, tcase.wantErr)
				require.ErrorIs(t, nameErr, tenantvo.ErrInvalidTenant)
			}
			tnt, err := tenant.NewTenant(slug, displayName, tcase.createdAt)
			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
				return
			}
			require.NoError(t, err)
			assert.True(t, slug.Equal(tnt.Slug()))
			assert.Equal(t, "Acme Corp", tnt.DisplayName())
			assert.True(t, tnt.Status().IsActive())
			assert.Equal(t, tcase.createdAt, tnt.CreatedAt())
		})
	}
}

func TestNewTenantRecordsTenantCreatedEvent(t *testing.T) {
	slug := mustTenantSlug(t, "acme")
	tnt, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme Corp"), orgTestTime)
	require.NoError(t, err)

	events := tnt.Events()
	require.Len(t, events, 1)
	created, ok := events[0].(tenant.TenantCreated)
	require.True(t, ok, "first event must be TenantCreated, got %T", events[0])
	assert.True(t, created.TenantID().Equal(tnt.ID()))
	assert.True(t, created.Slug().Equal(slug))
	assert.Equal(t, "Acme Corp", created.DisplayName())
	assert.Equal(t, orgTestTime, created.OccurredAt())
	assert.Equal(t, tenant.EventNameTenantCreated, created.EventName())
}

func TestReconstituteTenant(t *testing.T) {
	tenantID := tenantvo.NewTenantID(uuid.New())
	slug := mustTenantSlug(t, "acme")

	tnt, err := tenant.ReconstituteTenant(tenantID, slug, "Acme Corp", tenantvo.StatusActive, orgTestTime, orgTestTime)
	require.NoError(t, err)
	assert.True(t, tenantID.Equal(tnt.ID()))
	assert.Empty(t, tnt.Events(), "Reconstitute must not record events")

	_, err = tenant.ReconstituteTenant(tenantID, slug, "", tenantvo.StatusActive, orgTestTime, orgTestTime)
	require.Error(t, err)

	_, err = tenant.ReconstituteTenant(tenantID, slug, "Acme Corp", tenantvo.StatusActive, time.Time{}, orgTestTime)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestTenantSuspend(t *testing.T) {
	slug := mustTenantSlug(t, "acme")
	tnt, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme Corp"), orgTestTime)
	require.NoError(t, err)
	tnt.ClearEvents()

	suspendedAt := orgTestTime.Add(time.Hour)
	err = tnt.Suspend(suspendedAt)
	require.NoError(t, err)
	assert.False(t, tnt.Status().IsActive())

	events := tnt.Events()
	require.Len(t, events, 1)
	suspended, ok := events[0].(tenant.TenantSuspended)
	require.True(t, ok)
	assert.True(t, suspended.TenantID().Equal(tnt.ID()))
	assert.Equal(t, suspendedAt, suspended.OccurredAt())
	assert.Equal(t, tenant.EventNameTenantSuspended, suspended.EventName())

	err = tnt.Suspend(suspendedAt.Add(time.Hour))
	require.Error(t, err, "Suspend on an already-suspended tenant.Tenant must be rejected")
	assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestTenantSuspendRejectsZeroTimestamp(t *testing.T) {
	slug := mustTenantSlug(t, "acme")
	tnt, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme Corp"), orgTestTime)
	require.NoError(t, err)

	err = tnt.Suspend(time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestTenantActivate(t *testing.T) {
	slug := mustTenantSlug(t, "acme")
	tnt, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme Corp"), orgTestTime)
	require.NoError(t, err)
	require.NoError(t, tnt.Suspend(orgTestTime.Add(time.Hour)))
	tnt.ClearEvents()

	activatedAt := orgTestTime.Add(2 * time.Hour)
	err = tnt.Activate(activatedAt)
	require.NoError(t, err)
	assert.True(t, tnt.Status().IsActive())

	events := tnt.Events()
	require.Len(t, events, 1)
	activated, ok := events[0].(tenant.TenantActivated)
	require.True(t, ok, "event must be TenantActivated, got %T", events[0])
	assert.True(t, activated.TenantID().Equal(tnt.ID()))
	assert.Equal(t, activatedAt, activated.OccurredAt())
	assert.Equal(t, tenant.EventNameTenantActivated, activated.EventName())

	err = tnt.Activate(activatedAt.Add(time.Hour))
	require.Error(t, err, "Activate on an already-active tenant.Tenant must be rejected")
	assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestTenantActivateRejectsZeroTimestamp(t *testing.T) {
	slug := mustTenantSlug(t, "acme")
	tnt, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme Corp"), orgTestTime)
	require.NoError(t, err)
	require.NoError(t, tnt.Suspend(orgTestTime.Add(time.Hour)))

	err = tnt.Activate(time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestReconstituteTenantNeedsToKnowSinceWhenItIsActive(t *testing.T) {
	_, err := tenant.ReconstituteTenant(
		tenantvo.NewTenantID(uuid.New()), mustTenantSlug(t, "acme"), "Acme Corp", tenantvo.StatusActive, orgTestTime, time.Time{})

	require.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestANewTenantIsActiveSinceItWasCreated(t *testing.T) {
	acme := newTenantNamed(t, "acme")

	assert.Equal(t, orgTestTime, acme.ActiveSince())
}

func TestActivatingATenantAgainMovesTheMomentItIsActiveSince(t *testing.T) {
	acme := newTenantNamed(t, "acme")
	require.NoError(t, acme.Suspend(orgTestTime.Add(time.Hour)))
	reactivatedAt := orgTestTime.Add(2 * time.Hour)

	require.NoError(t, acme.Activate(reactivatedAt))

	assert.Equal(t, reactivatedAt, acme.ActiveSince())
	assert.Equal(t, orgTestTime, acme.CreatedAt())
}

func TestAMemberIsAdmittedSinceTheLaterOfTheirOwnActivationAndTheOneOfTheTenant(t *testing.T) {
	acme := newTenantNamed(t, "acme")
	member := newMember(t, acme)
	assert.Equal(t, orgTestTime, acme.AdmittingSince(member), "both are active since the same moment")

	require.NoError(t, acme.Suspend(orgTestTime.Add(time.Hour)))
	reactivatedAt := orgTestTime.Add(2 * time.Hour)
	require.NoError(t, acme.Activate(reactivatedAt))
	assert.Equal(t, reactivatedAt, acme.AdmittingSince(member), "the tenant came back after the member")

	require.NoError(t, member.Deactivate(organizationtest.OtherAdministrators(t, 1), orgTestTime.Add(3*time.Hour)))
	laterStill := orgTestTime.Add(4 * time.Hour)
	require.NoError(t, member.Reactivate(laterStill))
	assert.Equal(t, laterStill, acme.AdmittingSince(member), "the member came back after the tenant")
}
