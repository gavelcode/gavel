package suspend_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/tenant/suspend"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

func seedTenant(t *testing.T, tenants *memorg.TenantRepository, slugRaw string) tenant.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugRaw)
	require.NoError(t, err)
	foundTenant, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Display "+slugRaw), testTime)
	require.NoError(t, err)
	foundTenant.ClearEvents()
	require.NoError(t, tenants.Save(context.Background(), foundTenant))
	return foundTenant
}

func TestExecuteSuspendsTenant(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	foundTenant := seedTenant(t, tenants, "acme")

	cmd, err := suspend.NewCommand("acme", testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := suspend.NewHandler(tenants).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, foundTenant.ID().String(), result.TenantID)
	require.Len(t, result.Events, 1)
	assert.Equal(t, tenant.EventNameTenantSuspended, result.Events[0].Name)

	got, err := tenants.ByID(context.Background(), foundTenant.ID())
	require.NoError(t, err)
	assert.False(t, got.Status().IsActive())
}

func TestExecuteRejectsMissingTenant(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	cmd, err := suspend.NewCommand("ghost", testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = suspend.NewHandler(tenants).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, tenant.ErrTenantNotFound)
}

func TestExecuteRejectsDoubleSuspend(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	seedTenant(t, tenants, "acme")

	cmd, err := suspend.NewCommand("acme", testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = suspend.NewHandler(tenants).Execute(context.Background(), cmd)
	require.NoError(t, err)

	_, err = suspend.NewHandler(tenants).Execute(context.Background(), cmd)
	require.Error(t, err)
	require.ErrorIs(t, err, tenantvo.ErrInvalidTenant)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := suspend.NewCommand(" ", testTime)
	require.Error(t, err)
	require.ErrorIs(t, err, suspend.ErrInvalidCommand)

	_, err = suspend.NewCommand("acme", time.Time{})
	require.Error(t, err)
	require.ErrorIs(t, err, suspend.ErrInvalidCommand)
}

func TestNewCommandRefusesASlugThatIsNotOne(t *testing.T) {
	_, err := suspend.NewCommand("Not A Slug!", testTime)

	require.ErrorIs(t, err, suspend.ErrInvalidCommand)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.Contains(t, err.Error(), "tenant slug:")
}
