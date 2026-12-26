package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authenticationtest "github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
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

const (
	validHash    = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	validSecret  = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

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

func TestSessionRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, user.ID(), testTime, testTime.Add(24*time.Hour), testTime)
	require.NoError(t, err)
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	got, err := repo.ByTokenHash(context.Background(), sess.TokenHash())
	require.NoError(t, err)
	assert.True(t, user.ID().Equal(got.UserID()))
	assert.False(t, got.IsRevoked())

	missing, err := sessionvo.NewTokenHash(validHash)
	require.NoError(t, err)
	_, err = repo.ByTokenHash(context.Background(), missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, session.ErrNotFound)
}

func TestSessionRepoDeleteAllForUser(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, user.ID(), testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	require.NoError(t, repo.DeleteAllForUser(context.Background(), user.ID()))
	_, err = repo.ByTokenHash(context.Background(), sess.TokenHash())
	require.Error(t, err)
}

func TestSessionRepoDeleteExpired(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, user.ID(), testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess))

	n, err := repo.DeleteExpired(context.Background(), testTime.Add(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
}

func TestAPITokenRepoRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(30*24*time.Hour))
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

	missingID := apitokenvo.NewAPITokenID(uuid.New())
	_, err = repo.ByID(context.Background(), missingID)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)
}

func TestAPITokenRepoZeroExpiresAtMeansNeverExpires(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), authenticationtest.APITokenName(t, "perpetual"), scopes, testTime, time.Time{})
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, got.ExpiresAt().IsZero(), "zero expiresAt must round-trip through NULL")
}

func TestAPITokenRepoByTokenHashNotFound(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewAPITokenRepo(database)

	hash, err := apitokenvo.NewSecretHash(validHash)
	require.NoError(t, err)

	_, err = repo.ByTokenHash(context.Background(), hash)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)
}

func TestAPITokenRepoLastUsedAtRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)

	usedAt := testTime.Add(time.Hour)
	_, useErr := token.RecordUse(usedAt)
	require.NoError(t, useErr)
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, usedAt.Equal(got.LastUsedAt()))
}

func TestAPITokenRepoRevokedTokenRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))
	token, err = repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)

	require.NoError(t, token.Revoke(testTime.Add(time.Hour)))
	token.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), token))

	got, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, got.IsRevoked())
}

func TestSessionRepoRevokedSessionRoundTrip(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, user.ID(), testTime, testTime.Add(24*time.Hour), testTime)
	require.NoError(t, err)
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
	repo := pgauth.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, user.ID(), testTime, testTime.Add(24*time.Hour), testTime)
	require.NoError(t, err)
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
	repo := pgauth.NewSessionRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	other := seedUser(t, database, tenant.ID(), "bob@example.com")

	tok1, err := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	sess1, err := session.NewSession(tok1, user.ID(), testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess1.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess1))

	tok2, err := sessionvo.NewToken("BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB")
	require.NoError(t, err)
	sess2, err := session.NewSession(tok2, user.ID(), testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess2.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess2))

	tok3, err := sessionvo.NewToken("CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC")
	require.NoError(t, err)
	sess3, err := session.NewSession(tok3, other.ID(), testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess3.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), sess3))

	require.NoError(t, repo.DeleteAllForUser(context.Background(), user.ID()))

	_, err = repo.ByTokenHash(context.Background(), sess1.TokenHash())
	require.ErrorIs(t, err, session.ErrNotFound)
	_, err = repo.ByTokenHash(context.Background(), sess2.TokenHash())
	require.ErrorIs(t, err, session.ErrNotFound)

	got, err := repo.ByTokenHash(context.Background(), sess3.TokenHash())
	require.NoError(t, err)
	assert.True(t, other.ID().Equal(got.UserID()))
}

func TestSessionSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	sess, err := session.NewSession(tok, uservo.NewUserID(uuid.New()), testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	sess.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = pgauth.NewSessionRepo(database).Save(ctx, sess)
	assert.Error(t, err)
}

func TestSessionByTokenHashReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	hash, err := sessionvo.NewTokenHash(validHash)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = pgauth.NewSessionRepo(database).ByTokenHash(ctx, hash)
	require.Error(t, err)
	assert.NotErrorIs(t, err, session.ErrNotFound)
}

func TestSessionDeleteAllForUserReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := pgauth.NewSessionRepo(database).DeleteAllForUser(ctx, uservo.NewUserID(uuid.New()))
	assert.Error(t, err)
}

func TestSessionDeleteExpiredReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := pgauth.NewSessionRepo(database).DeleteExpired(ctx, testTime)
	assert.Error(t, err)
}

func TestAPITokenSaveReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	token, err := apitoken.NewAPIToken(secret, tenantvo.NewTenantID(uuid.New()), uservo.NewUserID(uuid.New()), authenticationtest.APITokenName(t, "cancel"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)
	token.ClearEvents()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = pgauth.NewAPITokenRepo(database).Save(ctx, token)
	assert.Error(t, err)
}

func TestAPITokenByIDReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := pgauth.NewAPITokenRepo(database).ByID(ctx, apitokenvo.NewAPITokenID(uuid.New()))
	require.Error(t, err)
	assert.NotErrorIs(t, err, apitoken.ErrNotFound)
}

func TestAPITokenRepoRefusesAStaleVersionSoAUseNeverBringsBackARevokedToken(t *testing.T) {
	database := setupDB(t)
	repo := pgauth.NewAPITokenRepo(database)
	tenant := seedTenant(t, database, "acme")
	user := seedUser(t, database, tenant.ID(), "alice@example.com")
	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	token, err := apitoken.NewAPIToken(secret, tenant.ID(), user.ID(), authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeIngest}, testTime, time.Time{})
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), token))
	using, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	revoking, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	require.NoError(t, revoking.Revoke(testTime.Add(time.Minute)))
	require.NoError(t, repo.Save(context.Background(), revoking))

	_, err = using.RecordUse(testTime.Add(2 * time.Minute))
	require.NoError(t, err)
	err = repo.Save(context.Background(), using)

	require.ErrorIs(t, err, apitoken.ErrConcurrentUpdate)
	stored, err := repo.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.True(t, stored.IsRevoked())
}
