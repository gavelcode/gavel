package database_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const (
	passwordCredentialsMigrationDatabase = "test_password_credentials_migration"
	sessionTokenText                     = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	apiTokenText                         = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

func TestPeopleOfBeforeKeepTheirPasswordsSessionsAndTokensWhenPasswordsLeaveTheUser(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, passwordCredentialsMigrationDatabase)
	_, err := provider.UpTo(ctx, 24)
	require.NoError(t, err)

	hasher := argon2.New(rand.Reader)
	chosen, err := password.NewPassword("ReviewPass1!")
	require.NoError(t, err)
	hash, err := hasher.Hash(context.Background(), chosen)
	require.NoError(t, err)
	tenantID := uuid.MustParse("aaaaaaaa-1111-0000-0000-000000000001")
	mustChangeID := uuid.MustParse("aaaaaaaa-1111-0000-0000-0000000000a1")
	settledID := uuid.MustParse("aaaaaaaa-1111-0000-0000-0000000000a2")
	createdAt := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, 'acme', 'Acme', 'active', $2)`, tenantID, createdAt)
	require.NoError(t, err)
	for _, user := range []struct {
		id         uuid.UUID
		email      string
		mustChange bool
	}{{mustChangeID, "new@acme.test", true}, {settledID, "old@acme.test", false}} {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_users (id, tenant_id, email, display_name, role, password_hash, must_change_password, is_active, created_at, last_login_at)
			 VALUES ($1, $2, $3, 'Person', 'admin', $4, $5, true, $6, $6)`,
			user.id, tenantID, user.email, hash.String(), user.mustChange, createdAt)
		require.NoError(t, err)
	}

	sessionToken, err := sessionvo.NewToken(sessionTokenText)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_sessions (id, token_hash, user_id, user_agent, ip_address, created_at, expires_at, last_seen_at)
		 VALUES ($1, $2, $3, 'Mozilla', '203.0.113.9', $4, $5, $4)`,
		uuid.New(), sessionvo.HashToken(sessionToken).String(), settledID, createdAt, createdAt.AddDate(10, 0, 0))
	require.NoError(t, err)
	secret, err := apitoken.NewSecret(apiTokenText)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_api_tokens (id, tenant_id, user_id, name, token_hash, token_prefix, scopes, created_at)
		 VALUES ($1, $2, $3, 'ci', $4, $5, '["read"]', $6)`,
		uuid.New(), tenantID, settledID, apitoken.HashSecret(secret).String(), secret.Prefix(), createdAt)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 26)
	require.NoError(t, err)

	credentials := pgauth.NewPasswordCredentialRepo(migrated)
	for _, id := range []uuid.UUID{mustChangeID, settledID} {
		credential, err := credentials.ByUserID(ctx, uservo.NewUserID(id))
		require.NoError(t, err)
		ok, err := hasher.Verify(context.Background(), "ReviewPass1!", credential.Hash())
		require.NoError(t, err)
		assert.True(t, ok, "the same password still opens the account")
		assert.True(t, createdAt.Equal(credential.ChangedAt()), "the password is dated from when the person was created")
		assert.Equal(t, 0, credential.FailedAttempts())
		assert.Equal(t, 1, credential.Version())
	}
	pending, err := credentials.ByUserID(ctx, uservo.NewUserID(mustChangeID))
	require.NoError(t, err)
	assert.True(t, pending.MustChange(), "who had to change the password still has to")
	settled, err := credentials.ByUserID(ctx, uservo.NewUserID(settledID))
	require.NoError(t, err)
	assert.False(t, settled.MustChange())

	var memberVersion int
	var memberActiveSince time.Time
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT version, active_since FROM iam_users WHERE id = $1`, settledID).Scan(&memberVersion, &memberActiveSince))
	assert.Equal(t, 1, memberVersion)

	liveSession, err := pgauth.NewSessionRepo(migrated).ByTokenHash(ctx, sessionvo.HashToken(sessionToken))
	require.NoError(t, err)
	assert.Equal(t, settledID.String(), liveSession.UserID().String())
	assert.True(t, settled.ChangedAt().Equal(liveSession.PasswordSetAt()), "the session belongs to the password the person had")
	assert.Equal(t, services.Admitted, services.AdmitSession(true, memberActiveSince, settled, liveSession, createdAt.AddDate(1, 0, 0)), "nobody is thrown out by the upgrade")
	liveToken, err := pgauth.NewAPITokenRepo(migrated).ByTokenHash(ctx, apitoken.HashSecret(secret))
	require.NoError(t, err)
	assert.Equal(t, settledID.String(), liveToken.UserID().String())

	var dropped int
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.columns
		 WHERE (table_name = 'iam_users' AND column_name IN ('password_hash', 'must_change_password', 'last_login_at'))
		    OR (table_name = 'iam_sessions' AND column_name IN ('user_agent', 'ip_address', 'last_seen_at'))`).Scan(&dropped))
	assert.Equal(t, 0, dropped)
}

const tokenNamesMigrationDatabase = "test_token_names_migration"

func TestTokensStoredWithUnprintableOrLongNamesCanStillBeReadAndRevokedAfterTheirNamesAreCleaned(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, tokenNamesMigrationDatabase)
	_, err := provider.UpTo(ctx, 24)
	require.NoError(t, err)
	hasher := argon2.New(rand.Reader)
	chosen, err := password.NewPassword("ReviewPass1!")
	require.NoError(t, err)
	hash, err := hasher.Hash(context.Background(), chosen)
	require.NoError(t, err)
	tenantID := uuid.MustParse("bbbbbbbb-1111-0000-0000-000000000001")
	userID := uuid.MustParse("bbbbbbbb-1111-0000-0000-0000000000a1")
	createdAt := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, 'acme', 'Acme', 'active', $2)`, tenantID, createdAt)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_users (id, tenant_id, email, display_name, role, password_hash, must_change_password, is_active, created_at)
		 VALUES ($1, $2, 'a@acme.test', 'A', 'admin', $3, false, true, $4)`, userID, tenantID, hash.String(), createdAt)
	require.NoError(t, err)

	nbsp, emsp := "\u00a0", "\u2003"
	names := []struct{ original, want string }{
		{"\x1b" + nbsp + "\x07", "token"},
		{emsp, "token"},
		{"\x1b[2J" + nbsp + "\n" + nbsp + "bot", "[2J" + nbsp + " " + nbsp + "bot"},
		{"a\x01" + strings.Repeat(nbsp, 150) + "b", "a"},
		{strings.Repeat("l", 120), strings.Repeat("l", 100)},
		{strings.Repeat("a", 99) + "  " + strings.Repeat("b", 10), strings.Repeat("a", 99)},
		{strings.Repeat("a", 98) + "\x01" + nbsp + "b", strings.Repeat("a", 98)},
		{strings.Repeat("x", 99) + "😀" + "tail", strings.Repeat("x", 99) + "😀"},
		{"Café Ñandú", "Café Ñandú"},
	}
	secrets := make([]apitoken.Secret, len(names))
	for index, name := range names {
		secrets[index], err = apitoken.NewSecret(fmt.Sprintf("gav_%043d", index))
		require.NoError(t, err)
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_api_tokens (id, tenant_id, user_id, name, token_hash, token_prefix, scopes, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, '["read"]', $7)`,
			uuid.New(), tenantID, userID, name.original, apitoken.HashSecret(secrets[index]).String(), secrets[index].Prefix(), createdAt)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 26)
	require.NoError(t, err)

	repo := pgauth.NewAPITokenRepo(migrated)
	revoke := revoketoken.NewHandler(repo)
	for index, name := range names {
		token, err := repo.ByTokenHash(ctx, apitoken.HashSecret(secrets[index]))
		require.NoError(t, err, "token %d is still read", index)
		assert.Equal(t, name.want, token.Name(), "name of token %d", index)
		cmd, err := revoketoken.NewCommand(token.ID().String(), userID.String(), createdAt.Add(time.Hour))
		require.NoError(t, err)
		_, err = revoke.Execute(ctx, cmd)
		require.NoError(t, err, "token %d is still revoked", index)
	}
	listed, total, err := pgauth.NewAPITokenFinder(migrated).ListOfUser(ctx, uservo.NewUserID(userID), 50, 0)
	require.NoError(t, err)
	assert.Equal(t, len(names), total)
	assert.Len(t, listed, len(names))
}

const activeSinceMigrationDatabase = "test_active_since_migration"

func TestPeopleOfBeforeAreActiveSinceTheyWereCreatedAndKeepTheirSessions(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, activeSinceMigrationDatabase)
	_, err := provider.UpTo(ctx, 25)
	require.NoError(t, err)
	hasher := argon2.New(rand.Reader)
	chosen, err := password.NewPassword("ReviewPass1!")
	require.NoError(t, err)
	hash, err := hasher.Hash(ctx, chosen)
	require.NoError(t, err)
	tenantID := uuid.MustParse("cccccccc-1111-0000-0000-000000000001")
	activeID := uuid.MustParse("cccccccc-1111-0000-0000-0000000000a1")
	inactiveID := uuid.MustParse("cccccccc-1111-0000-0000-0000000000a2")
	createdAt := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, 'acme', 'Acme', 'active', $2)`, tenantID, createdAt)
	require.NoError(t, err)
	for _, person := range []struct {
		id     uuid.UUID
		email  string
		active bool
	}{{activeID, "active@acme.test", true}, {inactiveID, "inactive@acme.test", false}} {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_users (id, tenant_id, email, display_name, role, is_active, created_at) VALUES ($1, $2, $3, 'Person', 'admin', $4, $5)`,
			person.id, tenantID, person.email, person.active, createdAt)
		require.NoError(t, err)
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO authentication_password_credentials (user_id, password_hash, must_change, changed_at) VALUES ($1, $2, false, $3)`,
			person.id, hash.String(), createdAt)
		require.NoError(t, err)
	}
	sessionToken, err := sessionvo.NewToken(sessionTokenText)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_sessions (id, token_hash, user_id, created_at, expires_at, password_set_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), sessionvo.HashToken(sessionToken).String(), activeID, createdAt.Add(time.Hour), createdAt.AddDate(10, 0, 0), createdAt)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 26)
	require.NoError(t, err)

	for _, id := range []uuid.UUID{activeID, inactiveID} {
		var activeSince time.Time
		require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT active_since FROM iam_users WHERE id = $1`, id).Scan(&activeSince))
		assert.True(t, createdAt.Equal(activeSince), "nobody is thrown out by the upgrade: they are active since they were created")
	}
	credential, err := pgauth.NewPasswordCredentialRepo(migrated).ByUserID(ctx, uservo.NewUserID(activeID))
	require.NoError(t, err)
	liveSession, err := pgauth.NewSessionRepo(migrated).ByTokenHash(ctx, sessionvo.HashToken(sessionToken))
	require.NoError(t, err)
	var activeSince time.Time
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT active_since FROM iam_users WHERE id = $1`, activeID).Scan(&activeSince))
	assert.Equal(t, services.Admitted, services.AdmitSession(true, activeSince, credential, liveSession, createdAt.AddDate(1, 0, 0)))
}
