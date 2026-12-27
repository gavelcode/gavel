package database_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pleadingCommitSeenMigrationDatabase = "test_pleading_commit_seen_migration"

func TestPleadingsFromBeforeKeepWhenTheCommitOfTheirRunWasFirstSeen(t *testing.T) {
	ctx := t.Context()
	migrated, provider := migratingDatabase(t, pleadingCommitSeenMigrationDatabase)
	_, err := provider.UpTo(ctx, 34)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000021")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000c1")
	otherTenantID := uuid.MustParse("99999999-0000-0000-0000-000000000022")
	otherProjectID := uuid.MustParse("99999999-0000-0000-0000-0000000000c2")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "cs1")
	insertTenantWithProject(t, migrated.DB, otherTenantID, otherProjectID, "cs2")

	runs := []struct {
		tenant, project         uuid.UUID
		commit, branch, started string
		seen                    string
	}{
		{tenantID, projectID, "judged", "feature", "2026-03-01T10:00:00Z", "2026-03-01T08:00:00Z"},
		{tenantID, projectID, "judged", "feature", "2026-03-01T12:00:00Z", "2026-03-01T08:00:00Z"},
		{tenantID, projectID, "judged", "other-branch", "2026-03-01T06:00:00Z", "2026-03-01T06:00:00Z"},
		{otherTenantID, otherProjectID, "judged", "feature", "2026-03-01T05:00:00Z", "2026-03-01T05:00:00Z"},
	}
	for _, run := range runs {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			uuid.New(), run.project, run.tenant, run.commit, run.branch, run.started, run.seen)
		require.NoError(t, err)
	}
	pleadings := []struct {
		number          int
		commit, started string
		want            string
	}{
		{1, "judged", "2026-03-01T12:00:00Z", "2026-03-01T08:00:00Z"},
		{2, "gone", "2026-03-02T09:30:00Z", "2026-03-02T09:30:00Z"},
	}
	for _, each := range pleadings {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO pleadings (id, project_id, tenant_id, number, title, petitioner, source_branch, target_branch, commit_sha, run_branch, run_started_at, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, 'title', '', 'feature', 'main', $5, 'feature', $6, $6, $6)`,
			uuid.New(), projectID, tenantID, each.number, each.commit, each.started)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 35)
	require.NoError(t, err)

	for _, each := range pleadings {
		var seen time.Time
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`SELECT run_commit_seen_at FROM pleadings WHERE number = $1`, each.number).Scan(&seen))
		want, parseErr := time.Parse(time.RFC3339, each.want)
		require.NoError(t, parseErr)
		assert.True(t, want.Equal(seen), "pleading %d: commit seen at %s, want %s", each.number, seen, each.want)
	}
	var nullable string
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT is_nullable FROM information_schema.columns WHERE table_name = 'pleadings' AND column_name = 'run_commit_seen_at'`).Scan(&nullable))
	assert.Equal(t, "NO", nullable)
}
