package database_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const findingsIDMigrationDatabase = "test_findings_id_migration"

func TestFindingsKeepTheirIdsAndGoOnPastTheLimitOfAnInteger(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, findingsIDMigrationDatabase)
	_, err := provider.UpTo(ctx, 29)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000011")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000b1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "f1")
	runID, evidenceID := uuid.New(), uuid.New()
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at) VALUES ($1, $2, $3, 'c1', 'main', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, runID, projectID, tenantID)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES ($1, $2, 'code_quality', 'tool', '2026-01-01T10:00:00Z')`, evidenceID, runID)
	require.NoError(t, err)
	insert := func() int64 {
		var id int64
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`INSERT INTO findings (evidence_id, casefile_id, project_id, tool, rule_id, severity, file_path, fingerprint, status)
			 VALUES ($1, $2, $3, 'tool', 'r', 'error', 'a.go', $4, 'new') RETURNING id::bigint`, evidenceID, runID, projectID, uuid.NewString()).Scan(&id))
		return id
	}
	before := insert()

	_, err = provider.UpTo(ctx, 30)
	require.NoError(t, err)

	var kept int64
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT id FROM findings`).Scan(&kept))
	assert.Equal(t, before, kept)
	_, err = migrated.DB.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('findings', 'id'), 2147483647)`)
	require.NoError(t, err)
	assert.Equal(t, int64(2147483648), insert())
}
