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

func TestStoredCredentialsThatCannotBeRebuiltAreAFaultOfTheServer(t *testing.T) {
	ctx := context.Background()
	type stored struct {
		person  uservo.UserID
		token   apitoken.APIToken
		session session.Session
	}
	tokenByID := func(db *database.DB, s stored) error {
		_, err := pgauth.NewAPITokenRepo(db).ByID(ctx, s.token.ID())
		return err
	}
	tokenByHash := func(db *database.DB, s stored) error {
		_, err := pgauth.NewAPITokenRepo(db).ByTokenHash(ctx, s.token.TokenHash())
		return err
	}
	listed := func(db *database.DB, s stored) error {
		_, _, err := pgauth.NewAPITokenFinder(db).ListOfUser(ctx, s.person, 10, 0)
		return err
	}
	cases := []struct {
		breakage  string
		statement string
		read      func(*database.DB, stored) error
	}{
		{"an api token without a name by id", `UPDATE iam_api_tokens SET name = ''`, tokenByID},
		{"an api token without a name by hash", `UPDATE iam_api_tokens SET name = ''`, tokenByHash},
		{"an api token with an unknown scope by id", `UPDATE iam_api_tokens SET scopes = '["everything"]'`, tokenByID},
		{"an api token with unreadable scopes in the list", `UPDATE iam_api_tokens SET scopes = '"not-array"'`, listed},
		{"a session without the moment its password was set", `ALTER TABLE iam_sessions ALTER COLUMN password_set_at DROP NOT NULL; UPDATE iam_sessions SET password_set_at = NULL`, func(db *database.DB, s stored) error {
			_, err := pgauth.NewSessionRepo(db).ByTokenHash(ctx, s.session.TokenHash())
			return err
		}},
		{"a password that is not a hash", `UPDATE authentication_password_credentials SET password_hash = 'plain'`, func(db *database.DB, s stored) error {
			_, err := pgauth.NewPasswordCredentialRepo(db).ByUserID(ctx, s.person)
			return err
		}},
	}
	for _, scenario := range cases {
		t.Run(scenario.breakage, func(t *testing.T) {
			db := setupDB(t)
			t.Cleanup(func() {
				_, restoreErr := db.ExecContext(ctx, `TRUNCATE iam_sessions; ALTER TABLE iam_sessions ALTER COLUMN password_set_at SET NOT NULL`)
				require.NoError(t, restoreErr)
			})
			organization := seedTenant(t, db, "acme")
			person := seedUser(t, db, organization.ID(), "alice@example.com")
			token := saveToken(t, db, organization.ID(), person.ID(), "ci-bot", testTime, time.Time{})
			authenticationtest.Credential(t, pgauth.NewPasswordCredentialRepo(db), memauth.NewFakeHasher(), person.ID(), "hunter22", false, testTime)
			secret, err := sessionvo.NewToken(validSession)
			require.NoError(t, err)
			opened, err := session.NewSession(secret, person.ID(), testTime, testTime.Add(time.Hour), testTime)
			require.NoError(t, err)
			opened.ClearEvents()
			require.NoError(t, pgauth.NewSessionRepo(db).Save(ctx, opened))
			_, err = db.ExecContext(ctx, scenario.statement)
			require.NoError(t, err)

			err = scenario.read(db, stored{person: person.ID(), token: token, session: opened})

			require.Error(t, err)
			assert.Equal(t, failure.Internal, failure.Of(err))
		})
	}
}
