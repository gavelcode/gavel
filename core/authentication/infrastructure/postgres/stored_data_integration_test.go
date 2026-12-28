package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type storedCredentials struct {
	person  uservo.UserID
	token   apitoken.APIToken
	session session.Session
}

func requireInternal(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func tokenByID(t *testing.T, testDB *database.DB, stored storedCredentials) {
	t.Helper()
	_, err := pgauth.NewAPITokenRepo(testDB).ByID(context.Background(), stored.token.ID())
	requireInternal(t, err)
}

func tokenByHash(t *testing.T, testDB *database.DB, stored storedCredentials) {
	t.Helper()
	_, err := pgauth.NewAPITokenRepo(testDB).ByTokenHash(context.Background(), stored.token.TokenHash())
	requireInternal(t, err)
}

func tokensListed(t *testing.T, testDB *database.DB, stored storedCredentials) {
	t.Helper()
	_, _, err := pgauth.NewAPITokenFinder(testDB).ListOfUser(context.Background(), stored.person, 10, 0)
	requireInternal(t, err)
}

func sessionByHash(t *testing.T, testDB *database.DB, stored storedCredentials) {
	t.Helper()
	_, err := pgauth.NewSessionRepo(testDB).ByTokenHash(context.Background(), stored.session.TokenHash())
	requireInternal(t, err)
}

func passwordOfPerson(t *testing.T, testDB *database.DB, stored storedCredentials) {
	t.Helper()
	_, err := pgauth.NewPasswordCredentialRepo(testDB).ByUserID(context.Background(), stored.person)
	requireInternal(t, err)
}

func TestStoredCredentialsThatCannotBeRebuiltAreAFaultOfTheServer(t *testing.T) {
	cases := []struct {
		breakage  string
		statement string
		read      func(*testing.T, *database.DB, storedCredentials)
	}{
		{"an api token without a name by id", `UPDATE iam_api_tokens SET name = ''`, tokenByID},
		{"an api token without a name by hash", `UPDATE iam_api_tokens SET name = ''`, tokenByHash},
		{"an api token with an unknown scope by id", `UPDATE iam_api_tokens SET scopes = '["everything"]'`, tokenByID},
		{"an api token with unreadable scopes in the list", `UPDATE iam_api_tokens SET scopes = '"not-array"'`, tokensListed},
		{"a session without the moment its password was set", `ALTER TABLE iam_sessions ALTER COLUMN password_set_at DROP NOT NULL; UPDATE iam_sessions SET password_set_at = NULL`, sessionByHash},
		{"a password that is not a hash", `UPDATE authentication_password_credentials SET password_hash = 'plain'`, passwordOfPerson},
	}
	for _, scenario := range cases {
		t.Run(scenario.breakage, func(t *testing.T) {
			testDB := setupDB(t)
			t.Cleanup(func() {
				_, restoreErr := testDB.ExecContext(context.Background(), `TRUNCATE iam_sessions; ALTER TABLE iam_sessions ALTER COLUMN password_set_at SET NOT NULL`)
				require.NoError(t, restoreErr)
			})
			organization := seedTenant(t, testDB, "acme")
			person := seedUser(t, testDB, organization.ID(), "alice@example.com")
			token := saveToken(t, testDB, organization.ID(), person.ID(), "ci-bot", testTime, time.Time{})
			authenticationtest.Credential(t, pgauth.NewPasswordCredentialRepo(testDB), memauth.NewFakeHasher(), person.ID(), "hunter22", false, testTime)
			secret, err := sessionvo.NewToken(validSession)
			require.NoError(t, err)
			opened, err := session.NewSession(secret, person.ID(), testTime, testTime.Add(time.Hour), testTime)
			require.NoError(t, err)
			opened.ClearEvents()
			require.NoError(t, pgauth.NewSessionRepo(testDB).Save(context.Background(), opened))
			_, err = testDB.ExecContext(context.Background(), scenario.statement)
			require.NoError(t, err)

			scenario.read(t, testDB, storedCredentials{person: person.ID(), token: token, session: opened})
		})
	}
}
