package memory_test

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
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	organizationtest "github.com/usegavel/gavel/core/organization/organizationtest"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

func newTenantForTest(t *testing.T, slugRaw string) tenantagg.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugRaw)
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, organizationtest.TenantDisplayName(t, "Display "+slugRaw), testTime)
	require.NoError(t, err)
	return tenant
}

func newUserForTest(t *testing.T, tenantID tenantvo.TenantID, emailRaw string) useragg.User {
	t.Helper()
	email, err := uservo.NewEmail(emailRaw)
	require.NoError(t, err)
	u, err := useragg.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	return u
}

func TestTenantRepository(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewTenantRepository()

	tenant := newTenantForTest(t, "acme")
	require.NoError(t, repo.Save(ctx, tenant))

	got, err := repo.ByID(ctx, tenant.ID())
	require.NoError(t, err)
	assert.True(t, tenant.ID().Equal(got.ID()))

	gotBySlug, err := repo.BySlug(ctx, tenant.Slug())
	require.NoError(t, err)
	assert.True(t, tenant.ID().Equal(gotBySlug.ID()))

	_, err = repo.ByID(ctx, tenantvo.TenantID{})
	require.Error(t, err)

	missing := tenantvo.NewTenantID(uuid.New())
	_, err = repo.ByID(ctx, missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrTenantNotFound)
}

func TestTenantRepositoryRejectsDuplicateSlug(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewTenantRepository()

	first := newTenantForTest(t, "acme")
	require.NoError(t, repo.Save(ctx, first))

	second := newTenantForTest(t, "acme")
	err := repo.Save(ctx, second)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrSlugTaken)
}

func TestTenantRepositorySaveAllowsUpdate(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewTenantRepository()

	tenant := newTenantForTest(t, "acme")
	require.NoError(t, repo.Save(ctx, tenant))
	require.NoError(t, tenant.Suspend(testTime.Add(time.Hour)))
	require.NoError(t, repo.Save(ctx, tenant), "save must accept updates to the same tenant id")
}

func TestUserRepository(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewUserRepository()

	tenantID := tenantvo.NewTenantID(uuid.New())
	user := newUserForTest(t, tenantID, "alice@example.com")
	require.NoError(t, repo.Save(ctx, user))

	got, err := repo.ByID(ctx, user.ID())
	require.NoError(t, err)
	assert.True(t, user.ID().Equal(got.ID()))

	gotByEmail, err := repo.ByEmail(ctx, tenantID, user.Email())
	require.NoError(t, err)
	assert.True(t, user.ID().Equal(gotByEmail.ID()))

	missing := uservo.NewUserID(uuid.New())
	_, err = repo.ByID(ctx, missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestUserRepositoryRejectsDuplicateEmailWithinTenant(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewUserRepository()

	tenantID := tenantvo.NewTenantID(uuid.New())
	first := newUserForTest(t, tenantID, "alice@example.com")
	require.NoError(t, repo.Save(ctx, first))

	second := newUserForTest(t, tenantID, "alice@example.com")
	err := repo.Save(ctx, second)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
}

func TestUserRepositoryAllowsSameEmailAcrossTenants(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewUserRepository()

	tenantA := tenantvo.NewTenantID(uuid.New())
	tenantB := tenantvo.NewTenantID(uuid.New())
	require.NoError(t, repo.Save(ctx, newUserForTest(t, tenantA, "alice@example.com")))
	require.NoError(t, repo.Save(ctx, newUserForTest(t, tenantB, "alice@example.com")))
}

func TestUserRepositoryCountByTenant(t *testing.T) {
	ctx := context.Background()
	repo := memorg.NewUserRepository()

	tenantID := tenantvo.NewTenantID(uuid.New())
	require.NoError(t, repo.Save(ctx, newUserForTest(t, tenantID, "a@example.com")))
	require.NoError(t, repo.Save(ctx, newUserForTest(t, tenantID, "b@example.com")))

	otherTenant := tenantvo.NewTenantID(uuid.New())
	require.NoError(t, repo.Save(ctx, newUserForTest(t, otherTenant, "a@example.com")))

	count, err := repo.CountByTenant(ctx, tenantID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	count, err = repo.CountByTenant(ctx, otherTenant)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestUserRepositoryKeepsTheContractOfEveryRepository(t *testing.T) {
	organizationtest.RunUserRepositoryContract(t, func(*testing.T) organizationtest.UserRepositorySubject {
		return organizationtest.UserRepositorySubject{
			Repository: memorg.NewUserRepository(),
			TenantID:   tenantvo.NewTenantID(uuid.New()),
		}
	})
}
