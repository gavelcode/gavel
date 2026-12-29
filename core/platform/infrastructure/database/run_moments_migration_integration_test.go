package database_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const runMomentsMigrationDatabase = "test_run_moments_migration"

func TestRunsFromBeforeKeepTheirMomentsAtTheWidthOfTheNewOnes(t *testing.T) {
	ctx := t.Context()
	migrated, provider := migratingDatabase(t, runMomentsMigrationDatabase)
	_, err := provider.UpTo(ctx, 36)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000037")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000e1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "rm")
	older := seedRun(t, migrated.DB, tenantID, projectID, "older")
	_, err = migrated.DB.ExecContext(ctx,
		`UPDATE casefiles SET started_at = '2026-03-01T10:00:07Z', commit_seen_at = '2026-03-01T10:00:05Z', created_at = '2026-03-01T10:00:08Z' WHERE id = $1`, older.id)
	require.NoError(t, err)
	broken := seedRun(t, migrated.DB, tenantID, projectID, "broken")
	_, err = migrated.DB.ExecContext(ctx,
		`UPDATE casefiles SET started_at = '', commit_seen_at = 'yesterday', created_at = '2026-13-45 10:00:08' WHERE id = $1`, broken.id)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 37)
	require.NoError(t, err, "a moment that cannot be read does not stop the server")

	var startedAt, seenAt, createdAt string
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT started_at, commit_seen_at, created_at FROM casefiles WHERE id = $1`, older.id).Scan(&startedAt, &seenAt, &createdAt))
	assert.Equal(t, "2026-03-01T10:00:07.000000Z", startedAt)
	assert.Equal(t, "2026-03-01T10:00:05.000000Z", seenAt)
	assert.Equal(t, "2026-03-01T10:00:08.000000Z", createdAt)

	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT started_at, commit_seen_at, created_at FROM casefiles WHERE id = $1`, broken.id).Scan(&startedAt, &seenAt, &createdAt))
	assert.Equal(t, []string{"", "yesterday", "2026-13-45 10:00:08"}, []string{startedAt, seenAt, createdAt})

	newer := seedRun(t, migrated.DB, tenantID, projectID, "newer")
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT created_at FROM casefiles WHERE id = $1`, newer.id).Scan(&createdAt))
	assert.Regexp(t, `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{6}Z$`, createdAt, "a run opened now is stored at the same width")
}
