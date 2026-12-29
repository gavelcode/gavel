package tenant_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func TestNewTenantRefusesAnEmptySlug(t *testing.T) {
	_, err := tenant.NewTenant(tenantvo.Slug{}, organizationtest.TenantDisplayName(t, "Acme"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

	require.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestReconstituteTenantRefusesWhatANewTenantCouldNotBe(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	id := tenantvo.NewTenantID(uuid.New())
	slug := organizationtest.TenantSlug(t, "acme")
	tests := map[string]func() (tenant.Tenant, error){
		"id": func() (tenant.Tenant, error) {
			return tenant.ReconstituteTenant(tenantvo.TenantID{}, slug, "Acme", tenantvo.StatusActive, at, at)
		},
		"slug": func() (tenant.Tenant, error) {
			return tenant.ReconstituteTenant(id, tenantvo.Slug{}, "Acme", tenantvo.StatusActive, at, at)
		},
		"status": func() (tenant.Tenant, error) {
			return tenant.ReconstituteTenant(id, slug, "Acme", tenantvo.Status{}, at, at)
		},
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := build()
			require.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
		})
	}
}
