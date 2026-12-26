package apitoken_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const validSecret = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

const validAPITokenHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func mustAPITokenSecret(t *testing.T) apitokenvo.Secret {
	t.Helper()
	s, err := apitokenvo.NewSecret(validSecret)
	require.NoError(t, err)
	return s
}

func TestNewAPIToken(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead, apitokenvo.ScopeIngest}
	createdAt := authTestTime
	expiresAt := authTestTime.Add(30 * 24 * time.Hour)

	tok, err := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, createdAt, expiresAt)
	require.NoError(t, err)

	assert.True(t, tenantID.Equal(tok.TenantID()))
	assert.True(t, userID.Equal(tok.UserID()))
	assert.Equal(t, "ci-bot", tok.Name())
	expectedHash := apitokenvo.HashSecret(secret)
	assert.True(t, expectedHash.Equal(tok.TokenHash()))
	assert.Equal(t, secret.Prefix(), tok.TokenPrefix())
	assert.True(t, apitokenvo.Scopes(scopes).Contains(apitokenvo.ScopeRead))
	assert.Equal(t, createdAt, tok.CreatedAt())
	assert.Equal(t, expiresAt, tok.ExpiresAt())
	assert.True(t, tok.LastUsedAt().IsZero())
	assert.False(t, tok.IsRevoked())
}

func TestNewAPITokenAcceptsZeroExpiresAtAsNeverExpires(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}

	tok, err := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "perpetual"), scopes, authTestTime, time.Time{})
	require.NoError(t, err)
	assert.True(t, tok.ExpiresAt().IsZero())
	assert.False(t, tok.IsExpired(authTestTime.AddDate(10, 0, 0)), "zero expiresAt means never expires")
}

func TestNewAPITokenRejectsInvalidInputs(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	createdAt := authTestTime

	cases := []struct {
		name     string
		secret   apitokenvo.Secret
		tenantID tenant.TenantID
		userID   user.UserID
		toolName string
		scopes   apitokenvo.Scopes
		usedAt   time.Time
		exp      time.Time
	}{
		{name: "empty name", secret: secret, tenantID: tenantID, userID: userID, toolName: "  ", scopes: scopes, usedAt: createdAt, exp: createdAt.Add(time.Hour)},
		{name: "empty scopes", secret: secret, tenantID: tenantID, userID: userID, toolName: "n", scopes: nil, usedAt: createdAt, exp: createdAt.Add(time.Hour)},
		{name: "zero createdAt", secret: secret, tenantID: tenantID, userID: userID, toolName: "n", scopes: scopes, usedAt: time.Time{}, exp: createdAt.Add(time.Hour)},
		{name: "expiresAt before createdAt", secret: secret, tenantID: tenantID, userID: userID, toolName: "n", scopes: scopes, usedAt: createdAt, exp: createdAt.Add(-time.Hour)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, _ := apitokenvo.NewName(tc.toolName)
			_, err := apitoken.NewAPIToken(tc.secret, tc.tenantID, tc.userID, name, tc.scopes, tc.usedAt, tc.exp)
			require.Error(t, err)
			assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
		})
	}
}

func TestNewAPITokenRecordsTokenIssuedEvent(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}

	tok, _ := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, authTestTime, authTestTime.Add(time.Hour))

	events := tok.Events()
	require.Len(t, events, 1)
	issued, ok := events[0].(apitoken.Issued)
	require.True(t, ok)
	assert.True(t, issued.TokenID().Equal(tok.ID()))
	assert.True(t, issued.UserID().Equal(userID))
	assert.True(t, issued.TenantID().Equal(tenantID))
	assert.Equal(t, "ci-bot", issued.Name())
	assert.Equal(t, authTestTime, issued.OccurredAt())
}

func TestReconstituteAPITokenRejectsInvalidInputs(t *testing.T) {
	tokenID := apitokenvo.NewAPITokenID(uuid.New())
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	hash, _ := apitokenvo.NewSecretHash(validAPITokenHash)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}

	cases := []struct {
		name        string
		tokenPrefix string
		toolName    string
		createdAt   time.Time
	}{
		{name: "empty tokenPrefix", tokenPrefix: "  ", toolName: "bot", createdAt: authTestTime},
		{name: "empty name", tokenPrefix: "gav_AAAAAAAA", toolName: "  ", createdAt: authTestTime},
		{name: "zero createdAt", tokenPrefix: "gav_AAAAAAAA", toolName: "bot", createdAt: time.Time{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := apitoken.ReconstituteAPIToken(tokenID, tenantID, userID, tc.toolName, hash, tc.tokenPrefix, scopes, tc.createdAt, authTestTime.Add(time.Hour), time.Time{}, false)
			require.Error(t, err)
			assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
		})
	}
}

func TestReconstituteAPIToken(t *testing.T) {
	tokenID := apitokenvo.NewAPITokenID(uuid.New())
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	hash, _ := apitokenvo.NewSecretHash(validAPITokenHash)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}

	tok, err := apitoken.ReconstituteAPIToken(tokenID, tenantID, userID, "ci-bot", hash, "gav_AAAAAAAA", scopes, authTestTime, authTestTime.Add(time.Hour), authTestTime.Add(30*time.Minute), false)
	require.NoError(t, err)
	assert.True(t, tokenID.Equal(tok.ID()))
	assert.Empty(t, tok.Events())
}

func TestAPITokenIsExpired(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	createdAt := authTestTime
	expiresAt := authTestTime.Add(time.Hour)

	tok, _ := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, createdAt, expiresAt)
	assert.False(t, tok.IsExpired(createdAt))
	assert.False(t, tok.IsExpired(expiresAt.Add(-time.Minute)))
	assert.True(t, tok.IsExpired(expiresAt))
}

func TestAPITokenTouchUsed(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}

	tok, _ := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, authTestTime, authTestTime.Add(time.Hour))
	tok.ClearEvents()

	usedAt := authTestTime.Add(30 * time.Minute)
	require.NoError(t, tok.TouchUsed(usedAt))
	assert.Equal(t, usedAt, tok.LastUsedAt())
	assert.Empty(t, tok.Events(), "TouchUsed must not record events")
}

func TestAPITokenRevoke(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}

	tok, _ := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, authTestTime, authTestTime.Add(time.Hour))
	tok.ClearEvents()

	usedAt := authTestTime.Add(10 * time.Minute)
	require.NoError(t, tok.Revoke(usedAt))
	assert.True(t, tok.IsRevoked())
	assert.True(t, tok.IsExpired(usedAt), "revoked token is expired regardless of expiresAt")

	events := tok.Events()
	require.Len(t, events, 1)
	revoked, ok := events[0].(apitoken.Revoked)
	require.True(t, ok)
	assert.True(t, revoked.TokenID().Equal(tok.ID()))
	assert.Equal(t, usedAt, revoked.OccurredAt())

	require.Error(t, tok.Revoke(usedAt.Add(time.Hour)), "double revoke must be rejected")
}

func TestAPITokenTouchUsedRejectsZeroTimestamp(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tok, _ := apitoken.NewAPIToken(secret, mustTenantID(t), mustUserID(t), authenticationtest.APITokenName(t, "bot"), apitokenvo.Scopes{apitokenvo.ScopeIngest}, authTestTime, authTestTime.Add(time.Hour))

	err := tok.TouchUsed(time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestAPITokenRevokeRejectsZeroTimestamp(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tok, _ := apitoken.NewAPIToken(secret, mustTenantID(t), mustUserID(t), authenticationtest.APITokenName(t, "bot"), apitokenvo.Scopes{apitokenvo.ScopeIngest}, authTestTime, authTestTime.Add(time.Hour))

	err := tok.Revoke(time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestAPITokenHasScope(t *testing.T) {
	secret := mustAPITokenSecret(t)
	tenantID := mustTenantID(t)
	userID := mustUserID(t)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest, apitokenvo.ScopeRead}

	tok, _ := apitoken.NewAPIToken(secret, tenantID, userID, authenticationtest.APITokenName(t, "ci-bot"), scopes, authTestTime, authTestTime.Add(time.Hour))
	assert.True(t, tok.HasScope(apitokenvo.ScopeIngest))
	assert.True(t, tok.HasScope(apitokenvo.ScopeRead))
	assert.False(t, tok.HasScope(apitokenvo.ScopeAdmin))
}
