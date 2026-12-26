package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

var provisionerTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func buildTenant(t *testing.T, slugRaw string) tenantagg.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugRaw)
	require.NoError(t, err)
	newTenant, err := tenantagg.NewTenant(slug, organizationtest.TenantDisplayName(t, "Display "+slugRaw), provisionerTestTime)
	require.NoError(t, err)
	return newTenant
}

func buildAdmin(t *testing.T, tenantID tenantvo.TenantID, emailRaw string) useragg.User {
	t.Helper()
	email, err := uservo.NewEmail(emailRaw)
	require.NoError(t, err)
	admin, err := useragg.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Administrator"), uservo.RoleAdmin, provisionerTestTime)
	require.NoError(t, err)
	return admin
}

func TestProvisionPersistsTenantAndAdmin(t *testing.T) {
	testDB := testkit.TestDB(t)
	ctx := context.Background()
	provisioner := postgres.NewTenantProvisioner(testDB)

	newTenant := buildTenant(t, "acme")
	admin := buildAdmin(t, newTenant.ID(), "admin@acme.com")
	require.NoError(t, provisioner.Provision(ctx, newTenant, admin))

	slug := organizationtest.TenantSlug(t, "acme")
	savedTenant, err := postgres.NewTenantRepo(testDB).BySlug(ctx, slug)
	require.NoError(t, err)
	assert.Equal(t, newTenant.ID().String(), savedTenant.ID().String())

	email := organizationtest.UserEmail(t, "admin@acme.com")
	savedAdmin, err := postgres.NewUserRepo(testDB).ByEmail(ctx, newTenant.ID(), email)
	require.NoError(t, err)
	assert.Equal(t, uservo.RoleAdmin, savedAdmin.Role())

	var (
		active       bool
		tenantStatus string
	)
	require.NoError(t, testDB.QueryRow(
		"SELECT is_active FROM iam_users WHERE email = 'admin@acme.com'").
		Scan(&active))
	assert.True(t, active, "the provisioned admin must be active")

	require.NoError(t, testDB.QueryRow(
		"SELECT status FROM iam_tenants WHERE slug = 'acme'").Scan(&tenantStatus))
	assert.Equal(t, "active", tenantStatus, "the provisioned tenant must be active")
}

func TestProvisionRollsBackTenantWhenAdminSaveFails(t *testing.T) {
	testDB := testkit.TestDB(t)
	ctx := context.Background()
	provisioner := postgres.NewTenantProvisioner(testDB)

	newTenant := buildTenant(t, "rollback")
	orphanTenantID := tenantvo.NewTenantID(uuid.New())
	admin := buildAdmin(t, orphanTenantID, "admin@rollback.com")

	err := provisioner.Provision(ctx, newTenant, admin)
	require.Error(t, err, "a failing admin save must fail the whole provision")

	slug := organizationtest.TenantSlug(t, "rollback")
	_, err = postgres.NewTenantRepo(testDB).BySlug(ctx, slug)
	require.ErrorIs(t, err, tenantagg.ErrTenantNotFound, "the tenant must be rolled back, not left orphaned")
}
