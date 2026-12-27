package database_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sourceMigrationDatabase = "test_source_migration"

func TestSourceCodeFromBeforeGoesToEachRunOfItsProjectAndCommitThatHasFindingsInTheFile(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, sourceMigrationDatabase)
	_, err := provider.UpTo(ctx, 27)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000001")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000a1")
	otherProjectID := uuid.MustParse("99999999-0000-0000-0000-0000000000a2")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "s1")
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO projects (id, key, name, tenant_id) VALUES ($1, 's2', 's2', $2)`, otherProjectID, tenantID)
	require.NoError(t, err)

	run := func(project uuid.UUID, commit string, findingFiles ...string) uuid.UUID {
		runID, evidenceID := uuid.New(), uuid.New()
		_, execErr := migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at, verdict_outcome, compared)
			 VALUES ($1, $2, $3, $4, 'main', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z', 'pass', true)`, runID, project, tenantID, commit)
		require.NoError(t, execErr)
		_, execErr = migrated.DB.ExecContext(ctx,
			`INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES ($1, $2, 'code_quality', 'tool', '2026-01-01T10:00:00Z')`, evidenceID, runID)
		require.NoError(t, execErr)
		for _, file := range findingFiles {
			_, execErr = migrated.DB.ExecContext(ctx,
				`INSERT INTO findings (evidence_id, casefile_id, project_id, tool, rule_id, severity, file_path, fingerprint, status)
				 VALUES ($1, $2, $3, 'tool', 'r', 'error', $4, $5, 'new')`, evidenceID, runID, project, file, uuid.NewString())
			require.NoError(t, execErr)
		}
		return runID
	}
	blob := func(project uuid.UUID, commit, file, content string) {
		_, execErr := migrated.DB.ExecContext(ctx,
			`INSERT INTO source_blobs (project_id, commit_sha, file_path, content, content_type, size_bytes) VALUES ($1, $2, $3, $4, 'text/plain', $5)`,
			project, commit, file, []byte(content), len(content))
		require.NoError(t, execErr)
	}

	withA := run(projectID, "c1", "a.go")
	withAAndB := run(projectID, "c1", "a.go", "dir/b.go")
	withNothingOfIt := run(projectID, "c1", "other.go")
	otherCommit := run(projectID, "c2", "a.go")
	otherProject := run(otherProjectID, "c1", "a.go")
	dotted := run(projectID, "c3", "./d.go")
	blob(projectID, "c1", "a.go", "package a")
	blob(projectID, "c1", "dir/b.go", "package b")
	blob(projectID, "c1", "unrelated.go", "package unrelated")
	blob(projectID, "c1", "../escape.go", "package escape")
	blob(projectID, "c1", "other.go", "package other")
	blob(projectID, "c2", "a.go", "package a2")
	blob(otherProjectID, "c1", "a.go", "package a3")
	blob(projectID, "c3", "./d.go", "package d")
	blob(projectID, "c3", "e/../f.go", "package f")
	blob(projectID, "c3", strings.Repeat("x", 1025), "package long")

	_, err = provider.UpTo(ctx, 29)
	require.NoError(t, err)

	stored := func(runID uuid.UUID) map[string]string {
		rows, queryErr := migrated.DB.QueryContext(ctx, `SELECT file_path, convert_from(content, 'UTF8') FROM casefile_sources WHERE casefile_id = $1`, runID)
		require.NoError(t, queryErr)
		defer func() { require.NoError(t, rows.Close()) }()
		files := map[string]string{}
		for rows.Next() {
			var path, content string
			require.NoError(t, rows.Scan(&path, &content))
			files[path] = content
		}
		require.NoError(t, rows.Err())
		return files
	}
	assert.Equal(t, map[string]string{"a.go": "package a"}, stored(withA))
	assert.Equal(t, map[string]string{"a.go": "package a", "dir/b.go": "package b"}, stored(withAAndB))
	assert.Equal(t, map[string]string{"other.go": "package other"}, stored(withNothingOfIt))
	assert.Equal(t, map[string]string{"a.go": "package a2"}, stored(otherCommit))
	assert.Equal(t, map[string]string{"a.go": "package a3"}, stored(otherProject))
	assert.Equal(t, map[string]string{"d.go": "package d"}, stored(dotted))

	var oldTable *string
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT to_regclass('source_blobs')::text`).Scan(&oldTable))
	assert.Nil(t, oldTable)
}

func TestSourceCodeOfARunIsDeletedWithTheRun(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, sourceMigrationDatabase+"_delete")
	_, err := provider.Up(ctx)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000011")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000b1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "s3")
	runID := uuid.New()
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at) VALUES ($1, $2, $3, 'c', 'main', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, runID, projectID, tenantID)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO casefile_sources (casefile_id, file_path, content) VALUES ($1, 'a.go', 'x')`, runID)
	require.NoError(t, err)

	_, err = migrated.DB.ExecContext(ctx, `DELETE FROM casefiles WHERE id = $1`, runID)
	require.NoError(t, err)

	var remaining int
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT count(*) FROM casefile_sources`).Scan(&remaining))
	assert.Zero(t, remaining)
}

func TestFindingsAreIndexedByRunAndFingerprint(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, sourceMigrationDatabase+"_index")
	_, err := provider.Up(ctx)
	require.NoError(t, err)

	rows, err := migrated.DB.QueryContext(ctx, `SELECT indexname, indexdef FROM pg_indexes WHERE tablename = 'findings'`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	definitions := map[string]string{}
	for rows.Next() {
		var name, definition string
		require.NoError(t, rows.Scan(&name, &definition))
		definitions[name] = definition
	}
	require.NoError(t, rows.Err())

	assert.Contains(t, definitions["idx_findings_casefile_fingerprint"], "(casefile_id, fingerprint)")
	assert.NotContains(t, definitions, "idx_findings_casefile")
}
