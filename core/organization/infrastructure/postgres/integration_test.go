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

const ()

func setupDB(t *testing.T) *database.DB { return testkit.TestDB(t) }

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
	hash, err := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	user, err := useragg.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, hash, organizationtest.PasswordChange(false), testTime)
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

	got, _ := repo.ByID(context.Background(), tenant.ID())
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
	hash, _ := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	user, err := useragg.NewUser(tenant.ID(), dup, organizationtest.UserDisplayName(t, "Other Alice"), uservo.RoleViewer, hash, organizationtest.PasswordChange(false), testTime)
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

func TestUserRepoUpdateLastLogin(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	loginTime := testTime.Add(2 * time.Hour)
	require.NoError(t, user.TouchLogin(loginTime))
	user.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), user))

	got, err := repo.ByID(context.Background(), user.ID())
	require.NoError(t, err)
	assert.True(t, loginTime.Equal(got.LastLoginAt()))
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
	assert.Error(t, err)
	assert.NotErrorIs(t, err, tenantagg.ErrTenantNotFound)
}

func TestUserSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	email, err := uservo.NewEmail("cancel@example.com")
	require.NoError(t, err)
	hash, err := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	user, err := useragg.NewUser(tenantvo.NewTenantID(uuid.New()), email, organizationtest.UserDisplayName(t, "Cancel"), uservo.RoleAdmin, hash, organizationtest.PasswordChange(false), testTime)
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
	assert.Error(t, err)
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
	assert.Error(t, err)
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
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "email")
}

func TestUserByIDReturnsErrorOnCorruptedPasswordHash(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		"UPDATE iam_users SET password_hash = 'x' WHERE id = ?", user.ID().UUID())
	require.NoError(t, err)

	_, err = pgorg.NewUserRepo(database).ByID(ctx, user.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "password hash")
}
