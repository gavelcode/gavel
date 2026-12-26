package tenant_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func TestNewTenantRefusesAnEmptySlug(t *testing.T) {
	_, err := tenant.NewTenant(tenantvo.Slug{}, organizationtest.TenantDisplayName(t, "Acme"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

	require.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}
