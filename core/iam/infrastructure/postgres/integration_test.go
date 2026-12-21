package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/session"
	tenantagg "github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	apitokenvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/session"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/iam/iamtest"
	"github.com/usegavel/gavel/core/iam/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

const (
	validHash    = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	validSecret  = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

func setupDB(t *testing.T) *database.DB { return testkit.TestDB(t) }

func seedTenant(t *testing.T, database *database.DB, slugRaw string) tenantagg.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugRaw)
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, iamtest.TenantDisplayName(t, "Display "+slugRaw), testTime)
	require.NoError(t, err)
	tenant.ClearEvents()
	require.NoError(t, postgres.NewTenantRepo(database).Save(context.Background(), tenant))
	return tenant
}

func seedUser(t *testing.T, database *database.DB, tenantID tenantvo.TenantID, emailRaw string) useragg.User {
	t.Helper()
	email, err := uservo.NewEmail(emailRaw)
	require.NoError(t, err)
	hash, err := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	user, err := useragg.NewUser(tenantID, email, iamtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, hash, iamtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	user.ClearEvents()
	require.NoError(t, postgres.NewUserRepo(database).Save(context.Background(), user))
	return user
}

func TestTenantRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewTenantRepo(database)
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
	repo := postgres.NewTenantRepo(database)
	tenant := seedTenant(t, database, "acme")

	require.NoError(t, tenant.Suspend(testTime.Add(time.Hour)))
	tenant.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), tenant))

	got, _ := repo.ByID(context.Background(), tenant.ID())
	assert.False(t, got.Status().IsActive())
}

func TestUserRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewUserRepo(database)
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
	user, err := useragg.NewUser(tenant.ID(), dup, iamtest.UserDisplayName(t, "Other Alice"), uservo.RoleViewer, hash, iamtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	user.ClearEvents()
	err = postgres.NewUserRepo(database).Save(context.Background(), user)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
}

func TestSessionRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, user.ID(), iamtest.UserAgent("Mozilla/5.0"), iamtest.IPAddress("203.0.113.42"), testTime, testTime.Add(24*time.Hour))
	require.NoError(t, err)
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	got, err := repo.ByTokenHash(context.Background(), sess.TokenHash())
	require.NoError(t, err)
	assert.True(t, user.ID().Equal(got.UserID()))
	assert.Equal(t, "Mozilla/5.0", got.UserAgent())
	assert.False(t, got.IsRevoked())

	missing, _ := sessionvo.NewTokenHash(validHash)
	_, err = repo.ByTokenHash(context.Background(), missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, session.ErrNotFound)
}

func TestSessionRepoDeleteAllForUser(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, user.ID(), iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	require.NoError(t, repo.DeleteAllForUser(context.Background(), user.ID()))
	_, err := repo.ByTokenHash(context.Background(), sess.TokenHash())
	require.Error(t, err)
}

func TestSessionRepoDeleteExpired(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, user.ID(), iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	n, err := repo.DeleteExpired(context.Background(), testTime.Add(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
}

func TestAPITokenRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, _ := apitokenvo.NewSecret(validSecret)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), iamtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, token.ID().Equal(got.ID()))
	assert.True(t, tenant.ID().Equal(got.TenantID()))
	assert.True(t, user.ID().Equal(got.UserID()))
	assert.Equal(t, "ci-bot", got.Name())
	assert.True(t, token.TokenHash().Equal(got.TokenHash()))
	assert.Equal(t, secret.Prefix(), got.TokenPrefix())
	gotScopes := got.Scopes()
	assert.Len(t, gotScopes, 2)
	assert.True(t, gotScopes.Contains(apitokenvo.ScopeIngest))
	assert.True(t, gotScopes.Contains(apitokenvo.ScopeRead))

	byHash, err := repo.ByTokenHash(context.Background(), token.TokenHash())
	require.NoError(t, err)
	assert.True(t, token.ID().Equal(byHash.ID()))

	list, err := repo.ListByUser(context.Background(), user.ID())
	require.NoError(t, err)
	assert.Len(t, list, 1)

	missingID := apitokenvo.NewAPITokenID(uuid.New())
	_, err = repo.ByID(context.Background(), missingID)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)
}

func TestAPITokenRepoZeroExpiresAtMeansNeverExpires(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, _ := apitokenvo.NewSecret(validSecret)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), iamtest.APITokenName(t, "perpetual"), scopes, testTime, time.Time{})
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, got.ExpiresAt().IsZero(), "zero expiresAt must round-trip through NULL")
}

func TestTenantRepoBySlugNotFound(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewTenantRepo(database)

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
	dup, err := tenantagg.NewTenant(slug, iamtest.TenantDisplayName(t, "Another Acme"), testTime)
	require.NoError(t, err)
	dup.ClearEvents()

	err = postgres.NewTenantRepo(database).Save(context.Background(), dup)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrSlugTaken)
}

func TestUserRepoByEmailNotFound(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")

	email, err := uservo.NewEmail("nobody@example.com")
	require.NoError(t, err)

	_, err = repo.ByEmail(context.Background(), tenant.ID(), email)
	require.Error(t, err)
	assert.ErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestUserRepoUpdateLastLogin(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewUserRepo(database)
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
	repo := postgres.NewUserRepo(database)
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

func TestAPITokenRepoByTokenHashNotFound(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)

	hash, err := apitokenvo.NewSecretHash(validHash)
	require.NoError(t, err)

	_, err = repo.ByTokenHash(context.Background(), hash)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)
}

func TestAPITokenRepoLastUsedAtRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, _ := apitokenvo.NewSecret(validSecret)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), iamtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)

	usedAt := testTime.Add(time.Hour)
	require.NoError(t, token.TouchUsed(usedAt))
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, usedAt.Equal(got.LastUsedAt()))
}

func TestAPITokenRepoListByUserEmpty(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	list, err := repo.ListByUser(context.Background(), user.ID())
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestAPITokenRepoListByUserOrdering(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret1, _ := apitokenvo.NewSecret("gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	tok1, err := apitoken.NewAPIToken(secret1, tenant.ID(), user.ID(), iamtest.APITokenName(t, "first"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)
	tok1.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), tok1))

	secret2, _ := apitokenvo.NewSecret("gav_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB")
	tok2, err := apitoken.NewAPIToken(secret2, tenant.ID(), user.ID(), iamtest.APITokenName(t, "second"), scopes, testTime.Add(time.Hour), testTime.Add(31*24*time.Hour))
	require.NoError(t, err)
	tok2.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), tok2))

	list, err := repo.ListByUser(context.Background(), user.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "second", list[0].Name())
	assert.Equal(t, "first", list[1].Name())
}

func TestAPITokenRepoRevokedTokenRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, _ := apitokenvo.NewSecret(validSecret)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), iamtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	require.NoError(t, token.Revoke(testTime.Add(time.Hour)))
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, got.IsRevoked())
}

func TestSessionRepoRevokedSessionRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, user.ID(), iamtest.UserAgent("Mozilla/5.0"), iamtest.IPAddress("203.0.113.42"), testTime, testTime.Add(24*time.Hour))
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	require.NoError(t, sess.Revoke(testTime.Add(time.Hour)))
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	got, err := repo.ByTokenHash(context.Background(), sess.TokenHash())
	require.NoError(t, err)
	assert.True(t, got.IsRevoked())
}

func TestSessionRepoDeleteExpiredIncludesRevoked(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, _ := sessionvo.NewToken(validSession)
	sess, _ := session.NewSession(tok, user.ID(), iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(24*time.Hour))
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	require.NoError(t, sess.Revoke(testTime.Add(time.Minute)))
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	n, err := repo.DeleteExpired(context.Background(), testTime)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "revoked sessions should be cleaned up regardless of expiry")
}

func TestSessionRepoDeleteAllForUserMultipleSessions(t *testing.T) {
	database := setupDB(t)
	repo := postgres.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	other := seedUser(t, database, tenant.ID(), "bob@example.com")

	tok1, _ := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	sess1, _ := session.NewSession(tok1, user.ID(), iamtest.UserAgent("ua1"), iamtest.IPAddress("ip1"), testTime, testTime.Add(time.Hour))
	sess1.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess1))

	tok2, _ := sessionvo.NewToken("BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB")
	sess2, _ := session.NewSession(tok2, user.ID(), iamtest.UserAgent("ua2"), iamtest.IPAddress("ip2"), testTime, testTime.Add(time.Hour))
	sess2.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess2))

	tok3, _ := sessionvo.NewToken("CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC")
	sess3, _ := session.NewSession(tok3, other.ID(), iamtest.UserAgent("ua3"), iamtest.IPAddress("ip3"), testTime, testTime.Add(time.Hour))
	sess3.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess3))

	require.NoError(t, repo.DeleteAllForUser(context.Background(), user.ID()))

	_, err := repo.ByTokenHash(context.Background(), sess1.TokenHash())
	assert.ErrorIs(t, err, session.ErrNotFound)
	_, err = repo.ByTokenHash(context.Background(), sess2.TokenHash())
	assert.ErrorIs(t, err, session.ErrNotFound)

	got, err := repo.ByTokenHash(context.Background(), sess3.TokenHash())
	require.NoError(t, err)
	assert.True(t, other.ID().Equal(got.UserID()))
}

func seedAPIToken(t *testing.T, database *database.DB, tenantID tenantvo.TenantID, userID uservo.UserID, secretStr string) apitoken.APIToken {
	t.Helper()
	secret, err := apitokenvo.NewSecret(secretStr)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenantID, userID, iamtest.APITokenName(t, "test-token"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, postgres.NewAPITokenRepo(database).Save(context.Background(), token))
	return token
}

func TestTenantSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	slug, err := tenantvo.NewSlug("cancel-save")
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, iamtest.TenantDisplayName(t, "Cancel Save"), testTime)
	require.NoError(t, err)
	tenant.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = postgres.NewTenantRepo(database).Save(ctx, tenant)
	assert.Error(t, err)
}

func TestTenantByIDReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := postgres.NewTenantRepo(database).ByID(ctx, tenantvo.NewTenantID(uuid.New()))
	assert.Error(t, err)
	assert.NotErrorIs(t, err, tenantagg.ErrTenantNotFound)
}

func TestUserSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	email, err := uservo.NewEmail("cancel@example.com")
	require.NoError(t, err)
	hash, err := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	user, err := useragg.NewUser(tenantvo.NewTenantID(uuid.New()), email, iamtest.UserDisplayName(t, "Cancel"), uservo.RoleAdmin, hash, iamtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	user.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = postgres.NewUserRepo(database).Save(ctx, user)
	assert.Error(t, err)
}

func TestUserCountByTenantReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := postgres.NewUserRepo(database).CountByTenant(ctx, tenantvo.NewTenantID(uuid.New()))
	assert.Error(t, err)
}

func TestUserByIDReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := postgres.NewUserRepo(database).ByID(ctx, uservo.NewUserID(uuid.New()))
	assert.Error(t, err)
	assert.NotErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestSessionSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, uservo.NewUserID(uuid.New()), iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	sess.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = postgres.NewSessionRepo(database).Save(ctx, sess)
	assert.Error(t, err)
}

func TestSessionByTokenHashReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	hash, err := sessionvo.NewTokenHash(validHash)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = postgres.NewSessionRepo(database).ByTokenHash(ctx, hash)
	assert.Error(t, err)
	assert.NotErrorIs(t, err, session.ErrNotFound)
}

func TestSessionDeleteAllForUserReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := postgres.NewSessionRepo(database).DeleteAllForUser(ctx, uservo.NewUserID(uuid.New()))
	assert.Error(t, err)
}

func TestSessionDeleteExpiredReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := postgres.NewSessionRepo(database).DeleteExpired(ctx, testTime)
	assert.Error(t, err)
}

func TestAPITokenSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenantvo.NewTenantID(uuid.New()), uservo.NewUserID(uuid.New()), iamtest.APITokenName(t, "cancel"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	token.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = postgres.NewAPITokenRepo(database).Save(ctx, token)
	assert.Error(t, err)
}

func TestAPITokenListByUserReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := postgres.NewAPITokenRepo(database).ListByUser(ctx, uservo.NewUserID(uuid.New()))
	assert.Error(t, err)
}

func TestAPITokenByIDReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := postgres.NewAPITokenRepo(database).ByID(ctx, apitokenvo.NewAPITokenID(uuid.New()))
	assert.Error(t, err)
	assert.NotErrorIs(t, err, apitoken.ErrNotFound)
}

func TestTenantByIDReturnsErrorOnCorruptedSlug(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		"UPDATE iam_tenants SET slug = '' WHERE id = ?", tenant.ID().UUID())
	require.NoError(t, err)

	_, err = postgres.NewTenantRepo(database).ByID(ctx, tenant.ID())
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

	_, err = postgres.NewUserRepo(database).ByID(ctx, user.ID())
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

	_, err = postgres.NewUserRepo(database).ByID(ctx, user.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "password hash")
}

func TestAPITokenListByUserReturnsErrorOnCorruptedTokenHash(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	seedAPIToken(t, database, tenant.ID(), user.ID(), validSecret)
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		"UPDATE iam_api_tokens SET token_hash = 'x' WHERE user_id = ?", user.ID().UUID())
	require.NoError(t, err)

	_, err = postgres.NewAPITokenRepo(database).ListByUser(ctx, user.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "token hash")
}

func TestAPITokenListByUserReturnsErrorOnCorruptedScopesJSON(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	seedAPIToken(t, database, tenant.ID(), user.ID(), validSecret)
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		`UPDATE iam_api_tokens SET scopes = '"not-array"' WHERE user_id = ?`, user.ID().UUID())
	require.NoError(t, err)

	_, err = postgres.NewAPITokenRepo(database).ListByUser(ctx, user.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal scopes")
}

func TestAPITokenListByUserReturnsErrorOnInvalidScope(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	seedAPIToken(t, database, tenant.ID(), user.ID(), validSecret)
	ctx := context.Background()

	_, err := database.ExecContext(ctx,
		`UPDATE iam_api_tokens SET scopes = '["invalid"]' WHERE user_id = ?`, user.ID().UUID())
	require.NoError(t, err)

	_, err = postgres.NewAPITokenRepo(database).ListByUser(ctx, user.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "scope")
}
