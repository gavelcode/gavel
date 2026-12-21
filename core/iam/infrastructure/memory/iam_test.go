package iam_test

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
	memiam "github.com/usegavel/gavel/core/iam/infrastructure/memory"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

const (
	validHash     = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	validSecret   = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	validSession  = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	validSession2 = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBA"
)

func newTenantForTest(t *testing.T, slugRaw string) tenantagg.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugRaw)
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, iamtest.TenantDisplayName(t, "Display "+slugRaw), testTime)
	require.NoError(t, err)
	return tenant
}

func newUserForTest(t *testing.T, tenantID tenantvo.TenantID, emailRaw string) useragg.User {
	t.Helper()
	email, err := uservo.NewEmail(emailRaw)
	require.NoError(t, err)
	hash, err := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	u, err := useragg.NewUser(tenantID, email, iamtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, hash, iamtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	return u
}

func TestTenantRepository(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewTenantRepository()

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
	repo := memiam.NewTenantRepository()

	first := newTenantForTest(t, "acme")
	require.NoError(t, repo.Save(ctx, first))

	second := newTenantForTest(t, "acme")
	err := repo.Save(ctx, second)
	require.Error(t, err)
	assert.ErrorIs(t, err, tenantagg.ErrSlugTaken)
}

func TestTenantRepositorySaveAllowsUpdate(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewTenantRepository()

	tenant := newTenantForTest(t, "acme")
	require.NoError(t, repo.Save(ctx, tenant))
	require.NoError(t, tenant.Suspend(testTime.Add(time.Hour)))
	require.NoError(t, repo.Save(ctx, tenant), "save must accept updates to the same tenant id")
}

func TestUserRepository(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewUserRepository()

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
	repo := memiam.NewUserRepository()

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
	repo := memiam.NewUserRepository()

	tenantA := tenantvo.NewTenantID(uuid.New())
	tenantB := tenantvo.NewTenantID(uuid.New())
	require.NoError(t, repo.Save(ctx, newUserForTest(t, tenantA, "alice@example.com")))
	require.NoError(t, repo.Save(ctx, newUserForTest(t, tenantB, "alice@example.com")))
}

func TestUserRepositoryCountByTenant(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewUserRepository()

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

func TestSessionRepository(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewSessionRepository()

	tok, _ := sessionvo.NewToken(validSession)
	uid := uservo.NewUserID(uuid.New())
	sess, err := session.NewSession(tok, uid, iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(24*time.Hour))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, sess))

	got, err := repo.ByTokenHash(ctx, sess.TokenHash())
	require.NoError(t, err)
	assert.True(t, sess.UserID().Equal(got.UserID()))

	missing, _ := sessionvo.NewTokenHash(validHash)
	_, err = repo.ByTokenHash(ctx, missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, session.ErrNotFound)
}

func TestSessionRepositoryDeleteAllForUser(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewSessionRepository()

	uid := uservo.NewUserID(uuid.New())
	tok1, _ := sessionvo.NewToken(validSession)
	session1, _ := session.NewSession(tok1, uid, iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(24*time.Hour))
	require.NoError(t, repo.Save(ctx, session1))

	tok2, _ := sessionvo.NewToken(validSession2)
	otherUser := uservo.NewUserID(uuid.New())
	session2, _ := session.NewSession(tok2, otherUser, iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(24*time.Hour))
	require.NoError(t, repo.Save(ctx, session2))

	require.NoError(t, repo.DeleteAllForUser(ctx, uid))
	_, err := repo.ByTokenHash(ctx, session1.TokenHash())
	require.Error(t, err, "uid's session must be gone")

	_, err = repo.ByTokenHash(ctx, session2.TokenHash())
	require.NoError(t, err, "other user's session must remain untouched")
}

func TestSessionRepositoryDeleteExpired(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewSessionRepository()

	tok, _ := sessionvo.NewToken(validSession)
	uid := uservo.NewUserID(uuid.New())
	sess, _ := session.NewSession(tok, uid, iamtest.UserAgent("ua"), iamtest.IPAddress("ip"), testTime, testTime.Add(time.Hour))
	require.NoError(t, repo.Save(ctx, sess))

	removed, err := repo.DeleteExpired(ctx, testTime.Add(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(1), removed)

	_, err = repo.ByTokenHash(ctx, sess.TokenHash())
	require.Error(t, err)
}

func TestAPITokenRepository(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewAPITokenRepository()

	secret, _ := apitokenvo.NewSecret(validSecret)
	tenantID := tenantvo.NewTenantID(uuid.New())
	uid := uservo.NewUserID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}

	tok, err := apitoken.NewAPIToken(secret, tenantID, uid, iamtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, tok))

	got, err := repo.ByID(ctx, tok.ID())
	require.NoError(t, err)
	assert.True(t, tok.ID().Equal(got.ID()))

	gotByHash, err := repo.ByTokenHash(ctx, tok.TokenHash())
	require.NoError(t, err)
	assert.True(t, tok.ID().Equal(gotByHash.ID()))

	missingID := apitokenvo.NewAPITokenID(uuid.New())
	_, err = repo.ByID(ctx, missingID)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)

	missingHash, _ := apitokenvo.NewSecretHash(validHash)
	_, err = repo.ByTokenHash(ctx, missingHash)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)
}

func TestAPITokenRepositoryListByUser(t *testing.T) {
	ctx := context.Background()
	repo := memiam.NewAPITokenRepository()

	secret, _ := apitokenvo.NewSecret(validSecret)
	tenantID := tenantvo.NewTenantID(uuid.New())
	uid := uservo.NewUserID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}

	tok1, _ := apitoken.NewAPIToken(secret, tenantID, uid, iamtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
	tok2, _ := apitoken.NewAPIToken(secret, tenantID, uid, iamtest.APITokenName(t, "release-bot"), scopes, testTime.Add(time.Minute), testTime.Add(time.Hour))
	require.NoError(t, repo.Save(ctx, tok1))
	require.NoError(t, repo.Save(ctx, tok2))

	otherUser := uservo.NewUserID(uuid.New())
	tok3, _ := apitoken.NewAPIToken(secret, tenantID, otherUser, iamtest.APITokenName(t, "personal"), scopes, testTime, testTime.Add(time.Hour))
	require.NoError(t, repo.Save(ctx, tok3))

	tokens, err := repo.ListByUser(ctx, uid)
	require.NoError(t, err)
	assert.Len(t, tokens, 2)
}
