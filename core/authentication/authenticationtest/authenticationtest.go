package authenticationtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func APITokenName(tb testing.TB, value string) apitokenvo.Name {
	tb.Helper()
	name, err := apitokenvo.NewName(value)
	require.NoError(tb, err)
	return name
}

func APITokenSecret(tb testing.TB, raw string) apitokenvo.Secret {
	tb.Helper()
	secret, err := apitokenvo.NewSecret(raw)
	require.NoError(tb, err)
	return secret
}

func SessionToken(tb testing.TB, raw string) sessionvo.Token {
	tb.Helper()
	token, err := sessionvo.NewToken(raw)
	require.NoError(tb, err)
	return token
}

func NewSession(tb testing.TB, raw string, userID uservo.UserID, createdAt, expiresAt time.Time) session.Session {
	tb.Helper()
	created, err := session.NewSession(SessionToken(tb, raw), userID, createdAt, expiresAt, createdAt)
	require.NoError(tb, err)
	return created
}

func Password(tb testing.TB, raw string) password.Password {
	tb.Helper()
	chosen, err := password.NewPassword(raw)
	require.NoError(tb, err)
	return chosen
}

func Credential(
	tb testing.TB, credentials authrepos.PasswordCredentialRepository, hasher services.PasswordHasher,
	userID uservo.UserID, plain string, mustChange bool, since time.Time,
) passwordcredential.PasswordCredential {
	tb.Helper()
	hash, err := hasher.Hash(tb.Context(), Password(tb, plain))
	require.NoError(tb, err)
	build := passwordcredential.NewChosenPasswordCredential
	if mustChange {
		build = passwordcredential.NewTemporaryPasswordCredential
	}
	credential, err := build(userID, hash, since)
	require.NoError(tb, err)
	require.NoError(tb, credentials.Save(tb.Context(), credential))
	saved, err := credentials.ByUserID(tb.Context(), userID)
	require.NoError(tb, err)
	return saved
}
