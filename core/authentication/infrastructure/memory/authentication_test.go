package memory_test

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
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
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

func TestSessionRepository(t *testing.T) {
	ctx := context.Background()
	repo := memauth.NewSessionRepository()

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	uid := uservo.NewUserID(uuid.New())
	sess, err := session.NewSession(tok, uid, testTime, testTime.Add(24*time.Hour), testTime)
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, sess))

	got, err := repo.ByTokenHash(ctx, sess.TokenHash())
	require.NoError(t, err)
	assert.True(t, sess.UserID().Equal(got.UserID()))

	missing, err := sessionvo.NewTokenHash(validHash)
	require.NoError(t, err)
	_, err = repo.ByTokenHash(ctx, missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, session.ErrNotFound)
}

func TestSessionRepositoryDeleteAllForUser(t *testing.T) {
	ctx := context.Background()
	repo := memauth.NewSessionRepository()

	uid := uservo.NewUserID(uuid.New())
	tok1, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	session1, err := session.NewSession(tok1, uid, testTime, testTime.Add(24*time.Hour), testTime)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, session1))

	tok2, err := sessionvo.NewToken(validSession2)
	require.NoError(t, err)
	otherUser := uservo.NewUserID(uuid.New())
	session2, err := session.NewSession(tok2, otherUser, testTime, testTime.Add(24*time.Hour), testTime)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, session2))

	require.NoError(t, repo.DeleteAllForUser(ctx, uid))
	_, err = repo.ByTokenHash(ctx, session1.TokenHash())
	require.Error(t, err, "uid's session must be gone")

	_, err = repo.ByTokenHash(ctx, session2.TokenHash())
	require.NoError(t, err, "other user's session must remain untouched")
}

func TestSessionRepositoryDeleteExpired(t *testing.T) {
	ctx := context.Background()
	repo := memauth.NewSessionRepository()

	tok, err := sessionvo.NewToken(validSession)
	require.NoError(t, err)
	uid := uservo.NewUserID(uuid.New())
	sess, err := session.NewSession(tok, uid, testTime, testTime.Add(time.Hour), testTime)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, sess))

	removed, err := repo.DeleteExpired(ctx, testTime.Add(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(1), removed)

	_, err = repo.ByTokenHash(ctx, sess.TokenHash())
	require.Error(t, err)
}

func TestAPITokenRepository(t *testing.T) {
	ctx := context.Background()
	repo := memauth.NewAPITokenRepository()

	secret, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	tenantID := tenantvo.NewTenantID(uuid.New())
	uid := uservo.NewUserID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}

	tok, err := apitoken.NewAPIToken(secret, tenantID, uid, authenticationtest.APITokenName(t, "ci-bot"), scopes, testTime, testTime.Add(time.Hour))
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
	require.ErrorIs(t, err, apitoken.ErrNotFound)

	missingHash, err := apitokenvo.NewSecretHash(validHash)
	require.NoError(t, err)
	_, err = repo.ByTokenHash(ctx, missingHash)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitoken.ErrNotFound)
}
