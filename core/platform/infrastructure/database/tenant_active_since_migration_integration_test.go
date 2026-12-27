package database_test

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
)

const tenantActiveSinceMigrationDatabase = "test_tenant_active_since_migration"

func TestOrganizationsOfBeforeAreActiveSinceTheyWereCreated(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, tenantActiveSinceMigrationDatabase)
	_, err := provider.UpTo(ctx, 30)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000001")
	suspendedID := uuid.MustParse("99999999-0000-0000-0000-000000000002")
	createdAt := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	for _, each := range []struct {
		id     uuid.UUID
		slug   string
		status string
	}{{tenantID, "acme", "active"}, {suspendedID, "gone", "suspended"}} {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, $2, $2, $3, $4)`,
			each.id, each.slug, each.status, createdAt)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 31)
	require.NoError(t, err)

	tenants := pgorg.NewTenantRepo(migrated)
	for _, id := range []uuid.UUID{tenantID, suspendedID} {
		found, findErr := tenants.ByID(ctx, tenantvo.NewTenantID(id))
		require.NoError(t, findErr)
		assert.True(t, createdAt.Equal(found.ActiveSince()), "%s is active since %s", found.Slug(), found.ActiveSince())
	}
}

const pendingPeopleMigrationDatabase = "test_pending_people_migration"

func TestPeopleOfBeforeWithoutAPasswordAreNotActiveAndTheOthersAreLeftAlone(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, pendingPeopleMigrationDatabase)
	_, err := provider.UpTo(ctx, 30)
	require.NoError(t, err)
	chosen, err := password.NewPassword("ReviewPass1!")
	require.NoError(t, err)
	hash, err := argon2.New(rand.Reader).Hash(ctx, chosen)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000011")
	enteredID := uuid.MustParse("99999999-0000-0000-0000-0000000000a1")
	halfID := uuid.MustParse("99999999-0000-0000-0000-0000000000a2")
	awayID := uuid.MustParse("99999999-0000-0000-0000-0000000000a3")
	createdAt := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, 'acme', 'Acme', 'active', $2)`, tenantID, createdAt)
	require.NoError(t, err)
	for _, person := range []struct {
		id       uuid.UUID
		email    string
		active   bool
		password bool
	}{{enteredID, "entered@acme.test", true, true}, {halfID, "half@acme.test", true, false}, {awayID, "away@acme.test", false, true}} {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_users (id, tenant_id, email, display_name, role, is_active, created_at, active_since) VALUES ($1, $2, $3, 'Person', 'admin', $4, $5, $5)`,
			person.id, tenantID, person.email, person.active, createdAt)
		require.NoError(t, err)
		if person.password {
			_, err = migrated.DB.ExecContext(ctx,
				`INSERT INTO authentication_password_credentials (user_id, password_hash, must_change, changed_at) VALUES ($1, $2, false, $3)`,
				person.id, hash.String(), createdAt)
			require.NoError(t, err)
		}
	}

	_, err = provider.UpTo(ctx, 31)
	require.NoError(t, err)

	users := pgorg.NewUserRepo(migrated)
	entered, err := users.ByID(ctx, uservo.NewUserID(enteredID))
	require.NoError(t, err)
	assert.True(t, entered.IsActive())
	assert.False(t, entered.IsPending())
	half, err := users.ByID(ctx, uservo.NewUserID(halfID))
	require.NoError(t, err)
	assert.False(t, half.IsActive(), "who has no password cannot be the administrator who keeps the organization")
	assert.True(t, half.IsPending())
	away, err := users.ByID(ctx, uservo.NewUserID(awayID))
	require.NoError(t, err)
	assert.False(t, away.IsActive())
	assert.False(t, away.IsPending(), "somebody a person deactivated stays as they left them")
}
