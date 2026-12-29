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
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	organizationtest "github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func setupDB(t *testing.T) *database.DB {
	t.Helper()
	return testkit.TestDB(t)
}

func seedTenant(t *testing.T, database *database.DB, slugRaw string) tenantagg.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugRaw)
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, organizationtest.TenantDisplayName(t, "Display "+slugRaw), testTime)
	require.NoError(t, err)
	tenant.ClearEvents()
	require.NoError(t, pgorg.NewTenantRepo(database).Save(context.Background(), tenant))
	return tenant
}

func seedUser(t *testing.T, database *database.DB, tenantID tenantvo.TenantID, emailRaw string) useragg.User {
	t.Helper()
	email, err := uservo.NewEmail(emailRaw)
	require.NoError(t, err)
	user, err := useragg.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	user.ClearEvents()
	require.NoError(t, pgorg.NewUserRepo(database).Save(context.Background(), user))
	return user
}

func TestTenantRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewTenantRepo(database)
	tenant := seedTenant(t, database, "acme")

	got, err := repo.ByID(context.Background(), tenant.ID())
	require.NoError(t, err)
	assert.True(t, tenant.ID().Equal(got.ID()))
	assert.Equal(t, tenant.Slug().String(), got.Slug().String())
	assert.Equal(t, tenant.DisplayName(), got.DisplayName())
	assert.True(t, got.Status().IsActive())
	assert.True(t, tenant.CreatedAt().Equal(got.CreatedAt()))

	bySlug, err := repo.BySlug(context.Background(), tenant.Slug())
	require.NoError(t, err)
	assert.True(t, tenant.ID().Equal(bySlug.ID()))

	missingID := tenantvo.NewTenantID(uuid.New())
	_, err = repo.ByID(context.Background(), missingID)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrTenantNotFound)
}

func TestTenantRepoUpdateOnConflict(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewTenantRepo(database)
	tenant := seedTenant(t, database, "acme")

	require.NoError(t, tenant.Suspend(testTime.Add(time.Hour)))
	tenant.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), tenant))

	got, err := repo.ByID(context.Background(), tenant.ID())
	require.NoError(t, err)
	assert.False(t, got.Status().IsActive())
}

func TestUserRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	got, err := repo.ByID(context.Background(), user.ID())
	require.NoError(t, err)
	assert.True(t, user.ID().Equal(got.ID()))
	assert.True(t, user.TenantID().Equal(got.TenantID()))
	assert.Equal(t, user.Email().String(), got.Email().String())
	assert.True(t, got.IsActive())

	byEmail, err := repo.ByEmail(context.Background(), tenant.ID(), user.Email())
	require.NoError(t, err)
	assert.True(t, user.ID().Equal(byEmail.ID()))

	count, err := repo.CountByTenant(context.Background(), tenant.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	missingID := uservo.NewUserID(uuid.New())
	_, err = repo.ByID(context.Background(), missingID)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestUserRepoRejectsDuplicateEmailWithinTenant(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	_ = seedUser(t, database, tenant.ID(), "alice@example.com")

	dup, err := uservo.NewEmail("alice@example.com")
	require.NoError(t, err)
	user, err := useragg.NewUser(tenant.ID(), dup, organizationtest.UserDisplayName(t, "Other Alice"), uservo.RoleViewer, testTime)
	require.NoError(t, err)
	user.ClearEvents()
	err = pgorg.NewUserRepo(database).Save(context.Background(), user)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
}

func TestTenantRepoBySlugNotFound(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewTenantRepo(database)

	slug, err := tenantvo.NewSlug("nonexistent")
	require.NoError(t, err)

	_, err = repo.BySlug(context.Background(), slug)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrTenantNotFound)
}

func TestTenantRepoRejectsDuplicateSlug(t *testing.T) {
	database := setupDB(t)
	_ = seedTenant(t, database, "acme")

	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	dup, err := tenantagg.NewTenant(slug, organizationtest.TenantDisplayName(t, "Another Acme"), testTime)
	require.NoError(t, err)
	dup.ClearEvents()

	err = pgorg.NewTenantRepo(database).Save(context.Background(), dup)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrSlugTaken)
}

func TestUserRepoByEmailNotFound(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")

	email, err := uservo.NewEmail("nobody@example.com")
	require.NoError(t, err)

	_, err = repo.ByEmail(context.Background(), tenant.ID(), email)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestUserRepoSaveAdvancesTheVersionAndRefusesAStaleOne(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	seeded := seedUser(t, database, tenant.ID(), "alice@example.com")

	first, err := repo.ByID(context.Background(), seeded.ID())
	require.NoError(t, err)
	second, err := repo.ByID(context.Background(), seeded.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, first.Version())

	require.NoError(t, first.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime.Add(time.Hour)))
	first.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), first))

	require.NoError(t, second.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime.Add(2*time.Hour)))
	second.ClearEvents()
	err = repo.Save(context.Background(), second)
	require.ErrorIs(t, err, useragg.ErrConcurrentUpdate)

	got, err := repo.ByID(context.Background(), seeded.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, got.Version())
	assert.False(t, got.IsActive())
}

func TestUserRepoCountByTenantMultipleUsers(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	other := seedTenant(t, database, "other")
	_ = seedUser(t, database, tenant.ID(), "alice@example.com")
	_ = seedUser(t, database, tenant.ID(), "bob@example.com")
	_ = seedUser(t, database, other.ID(), "carol@example.com")

	count, err := repo.CountByTenant(context.Background(), tenant.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	otherCount, err := repo.CountByTenant(context.Background(), other.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, otherCount)
}

func TestTenantSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	slug, err := tenantvo.NewSlug("cancel-save")
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, organizationtest.TenantDisplayName(t, "Cancel Save"), testTime)
	require.NoError(t, err)
	tenant.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = pgorg.NewTenantRepo(database).Save(ctx, tenant)
	assert.Error(t, err)
}

func TestTenantByIDReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := pgorg.NewTenantRepo(database).ByID(ctx, tenantvo.NewTenantID(uuid.New()))
	require.Error(t, err)
	assert.NotErrorIs(t, err, tenantagg.ErrTenantNotFound)
}

func TestUserSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	email, err := uservo.NewEmail("cancel@example.com")
	require.NoError(t, err)
	user, err := useragg.NewUser(tenantvo.NewTenantID(uuid.New()), email, organizationtest.UserDisplayName(t, "Cancel"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	user.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = pgorg.NewUserRepo(database).Save(ctx, user)
	assert.Error(t, err)
}

func TestUserCountByTenantReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := pgorg.NewUserRepo(database).CountByTenant(ctx, tenantvo.NewTenantID(uuid.New()))
	assert.Error(t, err)
}

func TestUserByIDReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := pgorg.NewUserRepo(database).ByID(ctx, uservo.NewUserID(uuid.New()))
	require.Error(t, err)
	assert.NotErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestTenantByIDReturnsErrorOnCorruptedSlug(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		"UPDATE iam_tenants SET slug = '' WHERE id = ?", tenant.ID().UUID())
	require.NoError(t, err)

	_, err = pgorg.NewTenantRepo(database).ByID(ctx, tenant.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "slug")
}

func TestUserByIDReturnsErrorOnCorruptedEmail(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		"UPDATE iam_users SET email = '' WHERE id = ?", user.ID().UUID())
	require.NoError(t, err)

	_, err = pgorg.NewUserRepo(database).ByID(ctx, user.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "email")
}

func TestTenantRepoKeepsSinceWhenTheTenantIsActive(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewTenantRepo(database)
	tenant := seedTenant(t, database, "acme")
	require.NoError(t, tenant.Suspend(testTime.Add(time.Hour)))
	reactivatedAt := testTime.Add(2 * time.Hour)
	require.NoError(t, tenant.Activate(reactivatedAt))
	tenant.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), tenant))

	got, err := repo.ByID(context.Background(), tenant.ID())

	require.NoError(t, err)
	assert.True(t, reactivatedAt.Equal(got.ActiveSince()), "active since %s", got.ActiveSince())
	assert.True(t, testTime.Equal(got.CreatedAt()))
}

func TestUserRepoStillReadsAndChangesAnEmailStoredBeforeTheRuleOfTheContract(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	ctx := context.Background()
	_, err := database.ExecContext(ctx, "UPDATE iam_users SET email = 'ops@corp.com,' WHERE id = ?", user.ID().UUID())
	require.NoError(t, err)
	stored, err := uservo.ReconstituteEmail("ops@corp.com,")
	require.NoError(t, err)

	found, err := repo.ByEmail(ctx, tenant.ID(), stored)
	require.NoError(t, err)
	assert.Equal(t, "ops@corp.com,", found.Email().String())
	require.NoError(t, found.ChangeEmail(organizationtest.UserEmail(t, "ops@corp.com"), testTime.Add(time.Hour)))
	require.NoError(t, repo.Save(ctx, found))

	changed, err := repo.ByID(ctx, user.ID())
	require.NoError(t, err)
	assert.Equal(t, "ops@corp.com", changed.Email().String())
}

func TestUserRepoRefusesAnEmailChangeToAnAddressOfAnotherPersonOfTheOrganization(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	first := seedUser(t, database, tenant.ID(), "alice@example.com")
	seedUser(t, database, tenant.ID(), "bob@example.com")
	found, err := repo.ByID(context.Background(), first.ID())
	require.NoError(t, err)
	require.NoError(t, found.ChangeEmail(organizationtest.UserEmail(t, "bob@example.com"), testTime.Add(time.Hour)))

	err = repo.Save(context.Background(), found)

	require.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
}

func TestUserRepoKeepsTheContractOfEveryRepository(t *testing.T) {
	organizationtest.RunUserRepositoryContract(t, func(t *testing.T) organizationtest.UserRepositorySubject {
		t.Helper()
		database := setupDB(t)
		home := seedTenant(t, database, "acme")
		return organizationtest.UserRepositorySubject{
			Repository: pgorg.NewUserRepo(database),
			TenantID:   home.ID(),
		}
	})
}
